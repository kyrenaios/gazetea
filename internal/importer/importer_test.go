package importer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kyrenaios/gazetea/internal/library"
)

func openLib(t *testing.T, p string) *library.Library {
	t.Helper()
	l, err := library.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func source(t *testing.T) string {
	src := openLib(t, t.TempDir())
	f := &library.Feed{Title: "Blog", FeedURL: "https://a/feed", ETag: "x"}
	if err := src.AddFeed(f, "News"); err != nil {
		t.Fatal(err)
	}
	es := []*library.Entry{{Title: "One", URL: "https://a/1", Seen: true}, {Title: "Two", URL: "https://a/2"}}
	if _, err := src.AddEntries(f, es); err != nil {
		t.Fatal(err)
	}
	if err := src.SetLater(es[1], true); err != nil {
		t.Fatal(err)
	}
	src.Appearance.Theme = "Nord"
	if err := src.SaveAppearance(); err != nil {
		t.Fatal(err)
	}
	return src.Path
}

func TestBulletty(t *testing.T) {
	src := source(t)
	l := openLib(t, t.TempDir())
	s, err := Bulletty(l, src, false)
	if err != nil || s != (Summary{Feeds: 1, Articles: 2, Later: 1}) {
		t.Fatalf("%+v, %v", s, err)
	}
	s, err = Bulletty(l, src, false)
	if err != nil || s != (Summary{Known: 1}) {
		t.Fatalf("second import: %+v, %v", s, err)
	}
	l = openLib(t, l.Path)
	if l.Appearance.Theme != "Nord" || len(l.Later()) != 1 || l.Categories[0].Unread() != 1 {
		t.Fatal("state not carried over")
	}
	if f := l.FindFeedURL("https://a/feed"); f.ETag != "" {
		t.Fatal("etag carried over: the first update could miss articles")
	}
	if _, err := Bulletty(l, l.Path, false); err == nil {
		t.Fatal("imported from itself")
	}
}

func TestFeedsOnly(t *testing.T) {
	l := openLib(t, t.TempDir())
	s, err := Bulletty(l, source(t), true)
	if err != nil || s != (Summary{Feeds: 1}) || l.Appearance.Theme == "Nord" {
		t.Fatalf("%+v, %v", s, err)
	}
}

func TestOPMLRoundTrip(t *testing.T) {
	in := filepath.Join(t.TempDir(), "in.opml")
	if err := os.WriteFile(in, []byte(`<opml version="1.0"><body><outline text="Top" xmlUrl="https://a/1"/>
<outline text="Tech"><outline text="A &amp; B" xmlUrl="https://a/2"/><outline text="Deep"><outline text="C" xmlUrl="https://a/3"/></outline></outline>
<outline text="bad" xmlUrl="file:///x"/></body></opml>`), 0o644); err != nil {
		t.Fatal(err)
	}
	l := openLib(t, t.TempDir())
	if s, err := OPML(l, in); err != nil || s.Feeds != 3 {
		t.Fatalf("%+v, %v", s, err)
	}
	out := filepath.Join(t.TempDir(), "out.opml")
	if err := ExportOPML(l, out); err != nil {
		t.Fatal(err)
	}
	l2 := openLib(t, t.TempDir())
	if s, err := OPML(l2, out); err != nil || s.Feeds != 3 || len(l2.Categories) != 3 {
		t.Fatalf("%+v, %v", s, err)
	}
	if f := l2.FindFeedURL("https://a/2"); f.Title != "A & B" || f.Category != "Tech" {
		t.Fatalf("%+v", f)
	}
}
