package feed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kyrenaios/gazetea/internal/library"
)

const atom = `

<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title type="html">A &lt;b&gt;bold&lt;/b&gt; blog</title>
<link rel="self" href="/feed"/><link href="https://ex.com/"/>
<entry><title type="html">Tom &amp;amp; &lt;i&gt;Jerry&lt;/i&gt;</title><id>tag:1</id><updated>2026-01-02T03:04:05Z</updated>
<link rel="replies" href="https://ex.com/comments"/><link rel="alternate" href="https://ex.com/post"/>
<content type="html">&lt;p&gt;Hi &lt;img src="/a.png" width="5" alt="pic"&gt;&lt;/p&gt;&lt;iframe src="https://www.youtube.com/embed/x"&gt;&lt;/iframe&gt;</content></entry>
<entry><id>tag:2</id><updated>2026-01-03T03:04:05Z</updated><content>No title here</content></entry></feed>  `

func TestParse(t *testing.T) {
	r, err := Parse([]byte(atom), "https://ex.com/feed")
	if err != nil {
		t.Fatal(err)
	}
	if r.Feed.Title != "A bold blog" || r.Feed.URL != "https://ex.com/" {
		t.Errorf("feed %+v", r.Feed)
	}
	e := r.Entries[0]
	if e.Title != "Tom & Jerry" || e.URL != "https://ex.com/post" {
		t.Errorf("entry %q %q", e.Title, e.URL)
	}
	for _, want := range []string{"![pic](https://ex.com/a.png)", "[▶ youtube.com](<https://www.youtube.com/embed/x>)"} {
		if !strings.Contains(e.Body, want) {
			t.Errorf("body %q lacks %q", e.Body, want)
		}
	}
	if got := r.Entries[1].Title; got != "No title here" {
		t.Errorf("fallback title %q", got)
	}
}

func TestUpdateCycle(t *testing.T) {
	fail := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			_, _ = w.Write([]byte(`<!DOCTYPE html><link rel="alternate" type="application/atom+xml" href="/feed">`))
		case fail:
			http.Error(w, "no", 500)
		case r.Header.Get("If-None-Match") == `"v1"`:
			w.WriteHeader(304)
		default:
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write([]byte(atom))
		}
	}))
	defer srv.Close()

	l, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, err := Discover(context.Background(), srv.URL+"/")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddFeed(r.Feed, ""); err != nil {
		t.Fatal(err)
	}
	if n, err := Apply(l, Done{Feed: r.Feed, Result: r}); n != 2 || err != nil {
		t.Fatalf("added %d, %v", n, err)
	}
	run := func(force bool) Done {
		var d Done
		for d = range UpdateAll(context.Background(), []*library.Feed{r.Feed}, true, force) {
			_, _ = Apply(l, d)
		}
		return d
	}
	if !run(false).Skipped {
		t.Error("a feed just checked was fetched again")
	}
	if d := run(true); d.Err != nil || !d.Result.NotModified {
		t.Errorf("the server's 304 was not used: %+v", d)
	}
	fail = true
	run(true)
	l, _ = library.Open(l.Path)
	f := l.FindFeedURL(srv.URL + "/feed")
	if f == nil || !strings.Contains(f.LastError, "500") || f.ETag != `"v1"` {
		t.Errorf("failure not stored: %+v", f)
	}
}

func TestCheckURL(t *testing.T) {
	for _, u := range []string{"", "ex.com", "file:///etc/passwd", "https://"} {
		if CheckURL(u) == nil {
			t.Errorf("%q accepted", u)
		}
	}
}
