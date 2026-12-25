package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func day(n int) Time { return Time{time.Date(2026, 1, n, 8, 0, 0, 0, time.UTC)} }

func open(t *testing.T, dir string) *Library {
	t.Helper()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func addFeed(t *testing.T, l *Library, title, url, cat string) *Feed {
	t.Helper()
	f := &Feed{Title: title, FeedURL: url}
	if err := l.AddFeed(f, cat); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSameTitleArticlesAreAllKept(t *testing.T) {
	l := open(t, t.TempDir())
	f := addFeed(t, l, "Weekly", "https://a/feed", "")
	mk := func() []*Entry {
		return []*Entry{{Title: "Links", URL: "https://a/1", Date: day(1)}, {Title: "Links", URL: "https://a/2", Date: day(2)}}
	}
	for want := 2; want >= 0; want -= 2 {
		if n, err := l.AddEntries(f, mk()); n != want || err != nil {
			t.Fatalf("added %d, %v; want %d", n, err, want)
		}
	}
	l = open(t, l.Path)
	if got := len(l.Entries()); got != 2 {
		t.Fatalf("%d articles after reopening", got)
	}
}

func TestRoundTrip(t *testing.T) {
	l := open(t, t.TempDir())
	f := addFeed(t, l, "全球之聲", "https://a/feed", " News/World ")
	body := "First\n\n---\n\n+++\n\nlast"
	in := &Entry{Title: "A \"quoted\" +++ title", Description: "x\n+++\ny", URL: "https://a/1", Date: day(1), Body: body}
	if _, err := l.AddEntries(f, []*Entry{in, {URL: "https://a/2", Date: day(2)}}); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSeen(in, true); err != nil {
		t.Fatal(err)
	}
	if err := l.SetLater(in, true); err != nil {
		t.Fatal(err)
	}
	l = open(t, l.Path)
	if l.Categories[0].Name != "News-World" || l.Categories[0].Unread() != 1 {
		t.Fatalf("category %+v", l.Categories[0])
	}
	later := l.Later()
	if len(later) != 1 {
		t.Fatalf("%d read later", len(later))
	}
	e := later[0]
	if e.Title != in.Title || e.Description != in.Description || e.Body != body || !e.Seen || !e.Date.Equal(in.Date.Time) {
		t.Fatalf("got %+v", e)
	}
	if err := l.DeleteFeed(e.Feed); err != nil {
		t.Fatal(err)
	}
	if len(l.Categories) != 0 || len(l.Later()) != 0 {
		t.Fatal("feed not fully deleted")
	}
}

func TestDuplicateFeeds(t *testing.T) {
	l := open(t, t.TempDir())
	addFeed(t, l, "Blog", "https://a/feed", "X")
	if l.AddFeed(&Feed{Title: "Other", FeedURL: "https://a/feed"}, "Y") == nil {
		t.Fatal("the same feed was added twice")
	}
	if f := addFeed(t, l, "Blog", "https://b/feed", "X"); f.Slug != "blog-2" {
		t.Fatalf("slug %q", f.Slug)
	}
}

func TestCategoryCannotEscape(t *testing.T) {
	l := open(t, t.TempDir())
	for _, c := range []string{"../../up", "..", "/abs", ".hidden"} {
		f := addFeed(t, l, "Blog", "https://a/"+c, c)
		if d := filepath.Dir(filepath.Dir(l.feedDir(f))); d != l.categories() || strings.HasPrefix(f.Category, ".") {
			t.Errorf("%q is stored in %q", c, l.feedDir(f))
		}
	}
}

func TestReadsBullettyHeader(t *testing.T) {
	for _, d := range []string{"+++", "---"} {
		e, err := parseEntry([]byte(d + "\ntitle = \"T\"\ndescription = 'D'\ndate = \"2026-03-28T12:29:32Z\"\nurl = \"u\"\nauthor = \"a\"\ntext = \"\"\nlastupdated = \"2026-03-29T00:01:52.381658188Z\"\nseen = true\n" + d + "\n\nBody\n"))
		if err != nil || e.Title != "T" || !e.Seen || e.Body != "Body" || e.Date.Day() != 28 {
			t.Fatalf("%s: %+v, %v", d, e, err)
		}
	}
	if _, err := parseEntry([]byte("no header")); err == nil {
		t.Fatal("no error for a file without a header")
	}
}

func TestFailedWriteKeepsState(t *testing.T) {
	l := open(t, t.TempDir())
	f := addFeed(t, l, "Blog", "https://a/feed", "X")
	e := &Entry{Title: "t", URL: "https://a/1"}
	if _, err := l.AddEntries(f, []*Entry{e}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(l.feedDir(f)); err != nil {
		t.Fatal(err)
	}
	if l.SetSeen(e, true) == nil || e.Seen || f.Unread != 1 {
		t.Fatal("article marked read though it wasn't saved")
	}
}
