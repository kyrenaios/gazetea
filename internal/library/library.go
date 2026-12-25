package library

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gosimple/slug"
	"github.com/pelletier/go-toml/v2"
)

const (
	categoriesDir   = "categories"
	feedFile        = ".feed.toml"
	laterFile       = ".later.toml"
	appearanceFile  = ".appearance.toml"
	DefaultCategory = "General"
	maxSlug         = 100
)

// Library is everything on disk, kept in memory. It isn't safe for use from
// several goroutines.
type Library struct {
	Path       string
	Categories []*Category
	Appearance Appearance

	later []string // paths below categories/, oldest first
}

// Open reads the library at path, creating an empty one if there's none.
func Open(path string) (*Library, error) {
	l := &Library{Path: path, Appearance: Appearance{TreeWidth: 30, ReaderWidth: 60, Theme: "bulletty"}}
	if err := os.MkdirAll(l.categories(), 0o755); err != nil {
		return nil, err
	}
	if err := readTOML(filepath.Join(path, appearanceFile), &l.Appearance); err != nil {
		slog.Error("appearance not loaded", "err", err)
	}
	return l, l.load()
}

func (l *Library) categories() string { return filepath.Join(l.Path, categoriesDir) }
func (l *Library) ThemesDir() string  { return filepath.Join(l.Path, "themes") }

func readTOML(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := toml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// writeFile replaces a file in one step, so a crash never leaves half of it.
func writeFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err2 := tmp.Close(); err == nil {
		err = err2
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func writeTOML(path string, v any) error {
	data, err := toml.Marshal(v)
	if err != nil {
		return err
	}
	return writeFile(path, data)
}

func (l *Library) load() error {
	dirs, err := os.ReadDir(l.categories())
	if err != nil {
		return err
	}
	l.Categories = nil
	for _, d := range dirs {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		c := &Category{Name: d.Name()}
		feeds, err := os.ReadDir(filepath.Join(l.categories(), d.Name()))
		if err != nil {
			return err
		}
		for _, fd := range feeds {
			if !fd.IsDir() {
				continue
			}
			dir := filepath.Join(l.categories(), c.Name, fd.Name())
			if _, err := os.Stat(filepath.Join(dir, feedFile)); err != nil {
				continue
			}
			f := &Feed{}
			if err := readTOML(filepath.Join(dir, feedFile), f); err != nil {
				slog.Error("feed not loaded", "err", err)
				continue
			}
			f.Slug, f.Category = fd.Name(), c.Name
			c.Feeds = append(c.Feeds, f)
		}
		l.Categories = append(l.Categories, c)
	}

	sem := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	for f := range l.Feeds() {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			l.loadEntries(f)
		})
	}
	wg.Wait()
	l.sort()
	return l.loadLater()
}

func (l *Library) loadEntries(f *Feed) {
	files, err := filepath.Glob(filepath.Join(escapeGlob(l.feedDir(f)), "*.md"))
	if err != nil {
		slog.Error("articles not loaded", "feed", f.Title, "err", err)
	}
	for _, p := range files {
		data, err := os.ReadFile(p)
		if err != nil {
			slog.Error("article not loaded", "err", err)
			continue
		}
		e, err := parseEntry(data)
		if err != nil {
			slog.Error("article not loaded", "file", p, "err", err)
			continue
		}
		e.Path, e.Feed = p, f
		f.Entries = append(f.Entries, e)
	}
	f.refresh()
}

func escapeGlob(p string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(p)
}

func (l *Library) feedDir(f *Feed) string { return filepath.Join(l.categories(), f.Category, f.Slug) }

func (f *Feed) refresh() {
	SortEntries(f.Entries)
	f.Unread = 0
	for _, e := range f.Entries {
		if !e.Seen {
			f.Unread++
		}
	}
}

// SortEntries sorts newest first.
func SortEntries(es []*Entry) {
	sort.SliceStable(es, func(i, j int) bool { return es[i].Date.After(es[j].Date.Time) })
}

func (l *Library) sort() {
	sort.Slice(l.Categories, func(i, j int) bool {
		return strings.ToLower(l.Categories[i].Title()) < strings.ToLower(l.Categories[j].Title())
	})
	for _, c := range l.Categories {
		sort.Slice(c.Feeds, func(i, j int) bool {
			return strings.ToLower(c.Feeds[i].Title) < strings.ToLower(c.Feeds[j].Title)
		})
	}
}

// Feeds goes over all feeds.
func (l *Library) Feeds() func(yield func(*Feed) bool) {
	return func(yield func(*Feed) bool) {
		for _, c := range l.Categories {
			for _, f := range c.Feeds {
				if !yield(f) {
					return
				}
			}
		}
	}
}

// parseEntry splits an article into its header, between two lines of +++ or
// ---, and its text.
func parseEntry(data []byte) (*Entry, error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	var delim string
	for _, d := range []string{"+++", "---"} {
		if bytes.HasPrefix(data, []byte(d+"\n")) {
			delim = d
		}
	}
	if delim == "" {
		return nil, errors.New("no header")
	}
	rest := string(data[len(delim)+1:])
	var firstErr error
	// A header value may itself hold a delimiter line, so go on to the next
	// one when the header doesn't parse.
	for from := 0; ; {
		i := strings.Index(rest[from:], "\n"+delim)
		if i < 0 {
			if firstErr == nil {
				firstErr = errors.New("header doesn't end")
			}
			return nil, firstErr
		}
		end := from + i
		e := &Entry{}
		err := toml.Unmarshal([]byte(rest[:end+1]), e)
		if err == nil {
			e.Body = strings.TrimSpace(rest[end+1+len(delim):])
			return e, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		from = end + 1
	}
}

func (e *Entry) bytes() ([]byte, error) {
	head, err := toml.Marshal(e)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "+++\n%s+++\n\n%s\n", head, e.Body), nil
}

func (e *Entry) save() error {
	data, err := e.bytes()
	if err != nil {
		return err
	}
	return writeFile(e.Path, data)
}

// SetSeen marks an article read or unread.
func (l *Library) SetSeen(e *Entry, seen bool) error {
	if e.Seen == seen {
		return nil
	}
	e.Seen = seen
	if err := e.save(); err != nil {
		e.Seen = !seen
		return err
	}
	if e.Feed != nil {
		if seen {
			e.Feed.Unread--
		} else {
			e.Feed.Unread++
		}
	}
	return nil
}

func cleanCategory(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '/' || r < ' ' {
			return '-'
		}
		return r
	}, name))
	name = strings.TrimLeft(name, ".")
	if len(name) > 200 {
		name = strings.ToValidUTF8(name[:200], "")
	}
	if name == "" {
		return DefaultCategory
	}
	return name
}

func (l *Library) category(name string) *Category {
	for _, c := range l.Categories {
		if c.Name == name || c.Title() == strings.TrimSpace(name) {
			return c
		}
	}
	return nil
}

func makeSlug(s, fallback string) string {
	s = slug.Make(s)
	if len(s) > maxSlug {
		s = strings.TrimRight(s[:maxSlug], "-")
	}
	if s == "" {
		return fallback
	}
	return s
}

// FindFeedURL returns the feed with the given feed address, if there is one.
func (l *Library) FindFeedURL(u string) *Feed {
	for f := range l.Feeds() {
		if f.FeedURL == u {
			return f
		}
	}
	return nil
}

// AddFeed stores a new feed without its articles.
func (l *Library) AddFeed(f *Feed, category string) error {
	if old := l.FindFeedURL(f.FeedURL); old != nil {
		return fmt.Errorf("already subscribed to %q, in %s", old.Title, strings.TrimSpace(old.Category))
	}
	c := l.category(category)
	if c == nil {
		c = l.category(cleanCategory(category))
	}
	isNew := c == nil
	if isNew {
		c = &Category{Name: cleanCategory(category)}
	}
	f.Category = c.Name
	if f.Slug == "" {
		f.Slug = makeSlug(f.Title, "feed")
	}
	base := f.Slug
	for n := 2; ; n++ {
		if _, err := os.Stat(l.feedDir(f)); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return err
		}
		f.Slug = fmt.Sprintf("%s-%d", base, n)
	}
	if err := os.MkdirAll(l.feedDir(f), 0o755); err != nil {
		return err
	}
	if err := l.SaveFeed(f); err != nil {
		return err
	}
	c.Feeds = append(c.Feeds, f)
	if isNew {
		l.Categories = append(l.Categories, c)
	}
	l.sort()
	return nil
}

func (l *Library) SaveFeed(f *Feed) error {
	return writeTOML(filepath.Join(l.feedDir(f), feedFile), f)
}

// RenameFeed changes a feed's title. An empty one brings back what the feed
// calls itself. Its directory keeps its name, as other files refer to it.
func (l *Library) RenameFeed(f *Feed, title string) error {
	was := *f
	original := f.OriginalTitle
	if original == "" {
		original = f.Title
	}
	if title == "" || title == original {
		f.Title, f.OriginalTitle = original, ""
	} else {
		f.Title, f.OriginalTitle = title, original
	}
	if err := l.SaveFeed(f); err != nil {
		f.Title, f.OriginalTitle = was.Title, was.OriginalTitle
		return err
	}
	l.sort()
	return nil
}

// DeleteFeed removes a feed and its articles.
func (l *Library) DeleteFeed(f *Feed) error {
	if err := os.RemoveAll(l.feedDir(f)); err != nil {
		return err
	}
	for i, c := range l.Categories {
		for j, g := range c.Feeds {
			if g != f {
				continue
			}
			c.Feeds = append(c.Feeds[:j], c.Feeds[j+1:]...)
			if len(c.Feeds) == 0 {
				// Fails, as it should, when other files are in there.
				_ = os.Remove(filepath.Join(l.categories(), c.Name))
				l.Categories = append(l.Categories[:i], l.Categories[i+1:]...)
			}
			return l.loadLater()
		}
	}
	return nil
}

func entryKeys(e *Entry) []string {
	var keys []string
	if e.URL != "" && e.URL != "NOURL" { // what bulletty stores for none
		keys = append(keys, "u"+e.URL)
	}
	return append(keys, "t"+e.Title+"\x00"+e.Date.UTC().Format(time.RFC3339))
}

// AddEntries stores the articles the feed doesn't have yet and returns how
// many those are. Articles are the same if they share their link, or their
// title and date.
func (l *Library) AddEntries(f *Feed, entries []*Entry) (int, error) {
	have := map[string]bool{}
	for _, e := range f.Entries {
		for _, k := range entryKeys(e) {
			have[k] = true
		}
	}
	defer f.refresh()
	added := 0
next:
	for _, e := range entries {
		keys := entryKeys(e)
		for _, k := range keys {
			if have[k] {
				continue next
			}
		}
		if e.LastUpdated.IsZero() {
			e.LastUpdated = Time{time.Now()}
		}
		data, err := e.bytes()
		if err != nil {
			return added, err
		}
		base := makeSlug(e.Title, "untitled")
		if e.Path != "" {
			base = strings.TrimSuffix(filepath.Base(e.Path), ".md")
		}
		path := filepath.Join(l.feedDir(f), base+".md")
		for n := 2; ; n++ {
			if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
				break
			} else if err != nil {
				return added, err
			}
			path = filepath.Join(l.feedDir(f), fmt.Sprintf("%s-%d.md", base, n))
		}
		if err := writeFile(path, data); err != nil {
			return added, err
		}
		e.Path, e.Feed = path, f
		f.Entries = append(f.Entries, e)
		for _, k := range keys {
			have[k] = true
		}
		added++
	}
	return added, nil
}

// Entries returns all articles, newest first.
func (l *Library) Entries() []*Entry {
	var out []*Entry
	for f := range l.Feeds() {
		out = append(out, f.Entries...)
	}
	SortEntries(out)
	return out
}

func (l *Library) SaveAppearance() error {
	return writeTOML(filepath.Join(l.Path, appearanceFile), l.Appearance)
}

type laterData struct {
	ReadLater []string `toml:"read_later"`
}

func (l *Library) rel(e *Entry) string {
	r, _ := filepath.Rel(l.categories(), e.Path)
	return r
}

func (l *Library) loadLater() error {
	var d laterData
	if err := readTOML(filepath.Join(l.Path, laterFile), &d); err != nil {
		return err
	}
	byPath := map[string]*Entry{}
	for f := range l.Feeds() {
		for _, e := range f.Entries {
			e.Later = false
			byPath[l.rel(e)] = e
		}
	}
	l.later = nil
	for _, p := range d.ReadLater {
		if e := byPath[p]; e != nil && !e.Later {
			e.Later = true
			l.later = append(l.later, p)
		}
	}
	return nil
}

// SetLater adds an article to Read Later or removes it.
func (l *Library) SetLater(e *Entry, later bool) error {
	if e.Later == later {
		return nil
	}
	p := l.rel(e)
	var list []string
	for _, q := range l.later {
		if q != p {
			list = append(list, q)
		}
	}
	if later {
		list = append(list, p)
	}
	if err := writeTOML(filepath.Join(l.Path, laterFile), laterData{list}); err != nil {
		return err
	}
	e.Later, l.later = later, list
	return nil
}

// Later returns the Read Later articles, latest added first.
func (l *Library) Later() []*Entry {
	byPath := map[string]*Entry{}
	for f := range l.Feeds() {
		for _, e := range f.Entries {
			if e.Later {
				byPath[l.rel(e)] = e
			}
		}
	}
	var out []*Entry
	for i := len(l.later) - 1; i >= 0; i-- {
		if e := byPath[l.later[i]]; e != nil {
			out = append(out, e)
		}
	}
	return out
}
