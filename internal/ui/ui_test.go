package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kyrenaios/gazetea/internal/config"
	"github.com/kyrenaios/gazetea/internal/feed"
	"github.com/kyrenaios/gazetea/internal/library"
	"github.com/kyrenaios/gazetea/internal/version"
)

// started holds the programs the interface would have run.
var started [][]string

func TestMain(m *testing.M) {
	start = func(cmd *exec.Cmd) error {
		started = append(started, cmd.Args)
		return nil
	}
	os.Exit(m.Run())
}

func TestOpenAndCopy(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":none")
	started = nil
	m := newTest(t)
	press(m, "l", "o", "y")
	got := fmt.Sprint(started)
	if got != "[[xdg-open https://f/1/0] [xclip -selection clipboard]]" {
		t.Errorf("started %s", got)
	}
}

func newTest(t *testing.T) *Model {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	l, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for c := range 2 {
		f := &library.Feed{Title: fmt.Sprintf("Feed %d 全球", c), FeedURL: fmt.Sprintf("https://f/%d", c), URL: "https://f"}
		if err := l.AddFeed(f, fmt.Sprintf("Cat %d", c)); err != nil {
			t.Fatal(err)
		}
		var es []*library.Entry
		for i := range 10 {
			es = append(es, &library.Entry{
				Title: fmt.Sprintf("Article %d-%d", c, i), URL: fmt.Sprintf("https://f/%d/%d", c, i),
				Date: library.Time{Time: time.Date(2025, 1, 20-i, c, 0, 0, 0, time.UTC)},
				Body: strings.Repeat("Some words 世界正在傾訴 to read.\n\n", 30) + "![a](/top.png)\n\n[one](https://one) [two](https://two)\n\n" +
					strings.Repeat("More words.\n\n", 40) + "![b](/end.png)\n\n| a | b |\n|---|---|\n| 1 | 2 |",
			})
		}
		if _, err := l.AddEntries(f, es); err != nil {
			t.Fatal(err)
		}
	}
	m := New(context.Background(), &config.Config{Images: "auto"}, l)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

var named = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "tab": {Code: tea.KeyTab},
	"space": {Code: tea.KeySpace, Text: " "}, "down": {Code: tea.KeyDown}, "up": {Code: tea.KeyUp}, "backspace": {Code: tea.KeyBackspace},
	"ctrl+d": {Code: 'd', Mod: tea.ModCtrl}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl}, "ctrl+l": {Code: 'l', Mod: tea.ModCtrl},
}

func press(m *Model, keys ...string) (cmd tea.Cmd) {
	for _, k := range keys {
		msg, ok := named[k]
		if !ok {
			msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		_, cmd = m.Update(msg)
	}
	return cmd
}

func screen(m *Model) string { return ansi.Strip(m.View().Content) }

func want(t *testing.T, m *Model, texts ...string) {
	t.Helper()
	s := screen(m)
	for _, x := range texts {
		if !strings.Contains(s, x) {
			t.Fatalf("no %q on the screen:\n%s", x, s)
		}
	}
}

func TestReadAndUndo(t *testing.T) {
	m := newTest(t)
	want(t, m, "All Articles", "20 unread · 20 articles", "Article 1-0")
	press(m, "l", "enter")
	if m.reader == nil || m.reader.entry().Title != "Article 1-0" || !m.reader.entry().Seen {
		t.Fatal("the first article isn't open and read")
	}
	press(m, "n", "p", "n", "q")
	if got := m.selected().Title; got != "Article 0-0" {
		t.Errorf("back at %s", got)
	}
	want(t, m, "18 unread · 20 articles")
	press(m, "R")
	if strings.Contains(screen(m), "unread ·") {
		t.Error("there are still unread articles")
	}
	press(m, "u")
	want(t, m, "18 unread · 20 articles")
	press(m, "r")
	want(t, m, "19 unread · 20 articles")
	press(m, "L", "h", "j")
	want(t, m, "1 article")
	if m.tree[m.treeSel].kind != nodeLater || len(m.entries) != 1 {
		t.Error("the article isn't in Read Later")
	}
}

func TestSearchAndFilter(t *testing.T) {
	m := newTest(t)
	press(m, "/", "1", "-", "3")
	want(t, m, "Search: 1-3", "Article 1-3")
	if len(m.entries) != 1 {
		t.Fatalf("%d results", len(m.entries))
	}
	press(m, "enter", "enter", "q")
	if len(m.entries) != 1 || m.reader != nil {
		t.Error("the search is gone after reading")
	}
	press(m, "esc")
	if len(m.entries) != 20 {
		t.Error("esc didn't clear the search")
	}
	press(m, "v")
	if len(m.entries) != 19 {
		t.Errorf("%d unread", len(m.entries))
	}
}

func TestFollowLinks(t *testing.T) {
	m := newTest(t)
	press(m, "l", "enter")
	for !strings.Contains(screen(m), "one") {
		press(m, "j")
	}
	for range 5 {
		press(m, "j")
	}
	press(m, "f")
	var got []string
	screen(m)
	for _, n := range m.reader.labels {
		got = append(got, m.reader.art.Links[n-1])
	}
	if strings.Join(got, " ") != "https://one https://two" {
		t.Errorf("links in view: %q", got)
	}
	want(t, m, "1ne 2wo", "Link number")
	press(m, "esc", "g", "g")
	if m.reader.off != 0 {
		t.Error("gg didn't go to the start")
	}
}

func TestPictures(t *testing.T) {
	m := newTest(t)
	press(m, "l", "enter", "G")
	line := func() string { return strings.Split(screen(m), "\n")[2] }
	before := line()
	img := image.NewNRGBA(image.Rect(0, 0, 400, 300))
	m.Update(picMsg{"https://f/top.png", img, nil})
	if got := line(); got != before {
		t.Errorf("the text moved when a picture above it loaded: %q, was %q", got, before)
	}
	m.Update(picMsg{"https://f/end.png", nil, errors.New("gone")})
	press(m, "G")
	want(t, m, "▣ b")
	if n := len(m.View().Images); n != 0 {
		t.Errorf("%d pictures at the end", n)
	}
	for len(m.View().Images) == 0 {
		press(m, "k")
	}
	press(m, "k", "k", "k", "k", "k", "k", "k", "k", "k", "k", "k", "k", "k", "k")
	m.lib.Appearance.ReaderWidth = 100
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 60})
	m.reader.off = m.reader.art.Images[0].Line - 10
	press(m, "?")
	box := m.dialogRect()
	ims := m.View().Images
	if len(ims) == 0 {
		t.Fatal("no picture beside the dialog")
	}
	for _, im := range ims {
		if im.Clip.Overlaps(box) {
			t.Errorf("a picture covers the dialog: %v, %v", im.Clip, box)
		}
	}
	press(m, "esc", "i")
	m.Update(picMsg{fullKey("https://f/top.png"), img, nil})
	if v := m.View(); len(v.Images) != 1 || v.Images[0].Height < 25 {
		t.Errorf("full screen: %+v", v.Images)
	}
	press(m, "esc", "q")
	if len(m.pics) != 0 {
		t.Error("pictures kept after closing the article")
	}
}

func TestThemeCancel(t *testing.T) {
	m := newTest(t)
	was := m.theme
	press(m, "t", "j", "j")
	if m.theme == was {
		t.Fatal("no preview")
	}
	press(m, "esc")
	if m.theme != was {
		t.Error("cancelling kept the theme")
	}
	press(m, "t", "j", "enter")
	if m.lib.Appearance.Theme != m.theme.Name || m.theme == was {
		t.Error("theme not saved")
	}
}

func TestAddRejectsBadAddress(t *testing.T) {
	m := newTest(t)
	press(m, "a", "f", "t", "p", ":", "/", "/", "x", "enter")
	want(t, m, "is not a web address")
}

// TestAnyKeys presses keys at random in windows of all sizes. Every line must
// fill the window exactly.
func TestAnyKeys(t *testing.T) {
	m := newTest(t)
	keys := strings.Split("j j j k l h n p r R u L v s / t a e ? i f g G < > 1 2 enter enter esc tab space down up backspace ctrl+d ctrl+u ctrl+l", " ")
	rnd := rand.New(rand.NewSource(1))
	img := image.NewNRGBA(image.Rect(0, 0, 900, 500))
	for i := range 4000 {
		var did string
		switch n := rnd.Intn(20); {
		case n == 0:
			w, h := 1+rnd.Intn(160), 1+rnd.Intn(50)
			did = fmt.Sprintf("size %dx%d", w, h)
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		case n == 1:
			did = "click"
			m.Update(tea.MouseClickMsg{X: rnd.Intn(max(1, m.w)), Y: rnd.Intn(max(1, m.h)), Button: tea.MouseLeft})
		case n == 2:
			did = "wheel"
			m.Update(tea.MouseWheelMsg{X: rnd.Intn(max(1, m.w)), Y: 3, Button: tea.MouseWheelDown})
		case n == 3:
			for k := range m.pics {
				did = "picture"
				m.Update(picMsg{k, img, nil})
				break
			}
		default:
			did = keys[rnd.Intn(len(keys))]
			press(m, did)
		}
		if m.w < 20 || m.h < 8 {
			m.View()
			continue
		}
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != m.h {
			t.Fatalf("step %d (%s): %d lines in a window of %d", i, did, len(lines), m.h)
		}
		for y, l := range lines {
			if w := ansi.StringWidth(l); w != m.w {
				t.Fatalf("step %d (%s): line %d is %d wide, not %d: %q", i, did, y, w, m.w, ansi.Strip(l))
			}
		}
	}
}

func TestSubtract(t *testing.T) {
	r := image.Rect(0, 0, 10, 10)
	boxes := []image.Rectangle{image.Rect(2, 2, 5, 5), image.Rect(4, 4, 12, 7)}
	area := 0
	for _, p := range subtract(r, boxes) {
		area += p.Dx() * p.Dy()
		for _, b := range boxes {
			if p.Overlaps(b) {
				t.Errorf("%v overlaps %v", p, b)
			}
		}
	}
	if area != 100-9-18+1 {
		t.Errorf("area %d", area)
	}
}

func TestSortFeeds(t *testing.T) {
	m := newTest(t)
	titles := func(m *Model) (out []string) {
		for _, n := range m.tree {
			if n.kind == nodeFeed {
				out = append(out, n.feed.Title[:6])
			}
		}
		return out
	}
	add := func(title, category string, dates ...time.Time) {
		t.Helper()
		f := &library.Feed{Title: title, FeedURL: "https://" + title, URL: "https://f"}
		if err := m.lib.AddFeed(f, category); err != nil {
			t.Fatal(err)
		}
		var es []*library.Entry
		for _, d := range dates {
			es = append(es, &library.Entry{Title: d.String(), URL: "https://f/" + title + d.String(), Date: library.Time{Time: d}})
		}
		if _, err := m.lib.AddEntries(f, es); err != nil {
			t.Fatal(err)
		}
	}
	day := func(d int) time.Time { return time.Date(2025, 2, d, 0, 0, 0, 0, time.UTC) }
	add("Feed 2", "Cat 0", day(1))
	add("Feed 3", "Cat 0") // empty
	add("Feed 4", "Cat 1", day(2), time.Now().AddDate(5, 0, 0))
	add("Feed 5", "Cat 9") // empty
	m.rebuild()
	if got := strings.Join(titles(m), ","); got != "Feed 0,Feed 2,Feed 3,Feed 1,Feed 4,Feed 5" {
		t.Errorf("by name: %s", got)
	}
	for m.tree[m.treeSel].feed == nil || m.tree[m.treeSel].feed.Title != "Feed 2" {
		press(m, "j")
	}
	press(m, "s")
	const newest = "Feed 4,Feed 1,Feed 2,Feed 0,Feed 3,Feed 5"
	if got := strings.Join(titles(m), ","); got != newest {
		t.Errorf("newest first: %s", got)
	}
	if m.tree[m.treeSel].feed.Title != "Feed 2" {
		t.Error("sorting changed what's selected")
	}
	// The choice is kept for the next start.
	l, err := library.Open(m.lib.Path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(titles(New(context.Background(), m.cfg, l)), ","); got != newest {
		t.Errorf("after a restart: %s", got)
	}
	press(m, "s")
	if got := strings.Join(titles(m), ","); got[:13] != "Feed 0,Feed 2" {
		t.Errorf("back to names: %s", got)
	}
}

func TestRenameFeed(t *testing.T) {
	m := newTest(t)
	press(m, "e")
	want(t, m, "Select a feed to rename it")
	press(m, "j", "j", "j")
	f := m.tree[m.treeSel].feed
	dir := filepath.Dir(f.Entries[0].Path)
	press(m, "e", "esc")
	if m.dialog != nil || f.OriginalTitle != "" {
		t.Error("cancelling renamed the feed")
	}
	press(m, "e", "ctrl+u", "Z", "z", "enter")
	want(t, m, "Renamed to Zz")
	if f.Title != "Zz" || f.OriginalTitle != "Feed 0 全球" || m.tree[m.treeSel].feed != f {
		t.Errorf("after renaming: %q, was %q", f.Title, f.OriginalTitle)
	}
	press(m, "/", "Z", "z")
	if len(m.entries) != 10 {
		t.Errorf("the search finds %d articles by the new name", len(m.entries))
	}
	press(m, "esc")
	// The name lasts through an update and a restart.
	if _, err := feed.Apply(m.lib, feed.Done{Feed: f, Result: &feed.Result{Feed: &library.Feed{Title: "Feed 0 全球"}}}); err != nil {
		t.Fatal(err)
	}
	l, err := library.Open(m.lib.Path)
	if err != nil {
		t.Fatal(err)
	}
	g := l.FindFeedURL(f.FeedURL)
	if g.Title != "Zz" || len(g.Entries) != 10 || filepath.Dir(g.Entries[0].Path) != dir {
		t.Errorf("after a restart: %q with %d articles", g.Title, len(g.Entries))
	}
	press(m, "e")
	want(t, m, "Empty for the original: Feed 0")
	press(m, "ctrl+u", "enter")
	if f.Title != "Feed 0 全球" || f.OriginalTitle != "" {
		t.Errorf("the original name didn't come back: %q", f.Title)
	}
}

func TestAbout(t *testing.T) {
	m := newTest(t)
	press(m, "?")
	want(t, m, "Moving")
	press(m, "tab")
	want(t, m, "gazetea "+version.Version, "Inspired by bulletty", "Bruno Croci", "MIT License")
	press(m, "tab")
	want(t, m, "Moving")
	press(m, "?")
	if m.dialog != nil {
		t.Error("the help is still open")
	}
}

func TestTreeBesideArticle(t *testing.T) {
	m := newTest(t)
	press(m, "l", "enter")
	if strings.Contains(screen(m), "Read Later") {
		t.Error("the tree is shown without room for it")
	}
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	want(t, m, "Read Later", "Article 1-0", "min read")
	click := func(x, y int) { m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) }
	body := m.bodyRect().Min.Y
	click(5, body+2) // the empty line under Read Later
	if m.reader == nil || !m.inList {
		t.Fatal("clicking nothing closed the article or moved the focus to the tree")
	}
	click(5, m.headRow())
	if m.reader == nil || !m.inList || !m.lib.Appearance.NewestFirst {
		t.Error("clicking the heading didn't only sort")
	}
	click(5, m.headRow())
	click(5, body+4)
	if m.reader != nil || m.tree[m.treeSel].feed == nil || len(m.entries) != 10 {
		t.Error("clicking a feed didn't show its articles")
	}
}

// TestLicenses checks that the About tab knows every module in the program.
func TestLicenses(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{.Path}}{{end}}", "../..").Output()
	if err != nil {
		t.Skip("go list: ", err)
	}
	used := map[string]bool{}
	for _, p := range strings.Fields(string(out)) {
		used[p] = true
		if licenses[p] == "" && p != "github.com/kyrenaios/gazetea" {
			t.Errorf("no license for %s", p)
		}
	}
	for p := range licenses {
		if !used[p] {
			t.Errorf("%s isn't used", p)
		}
	}
}

// TestContrast checks that text can be read in every theme.
func TestContrast(t *testing.T) {
	for _, th := range newTest(t).themes {
		s := newSkin(th)
		for _, bg := range []color.Color{s.page, s.panel, s.selected(s.page, true), s.selected(s.panel, true)} {
			for i, fg := range []color.Color{s.text, s.strong, s.dim, s.faint, s.accent, s.unread, s.warn} {
				if c, least := contrast(fg, bg), []float64{4, 5, 3, 2.3, 2.3, 2.3, 2.3}[i]; c < least {
					t.Errorf("%s: color %d has a contrast of %.1f", th.Name, i, c)
				}
			}
		}
	}
}
