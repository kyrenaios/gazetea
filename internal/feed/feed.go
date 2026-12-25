// Package feed downloads and reads RSS, Atom and JSON feeds.
package feed

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
	xhtml "golang.org/x/net/html"

	"github.com/kyrenaios/gazetea/internal/library"
)

const (
	UserAgent = "gazetea/0.1"
	maxFeed   = 32 << 20
	timeout   = 30 * time.Second
)

var Client = &http.Client{Timeout: timeout}

// Result is what a feed's server returned.
type Result struct {
	Feed    *library.Feed // title, links and validators; nil if not modified
	Entries []*library.Entry
	// NotModified is set when the server has nothing new.
	NotModified bool
}

func get(ctx context.Context, link, etag, modified string) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/atom+xml, application/rss+xml, application/feed+json, application/xml;q=0.9, text/html;q=0.8, */*;q=0.5")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if modified != "" {
		req.Header.Set("If-Modified-Since", modified)
	}
	resp, err := Client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return resp, nil, nil
	}
	if resp.StatusCode/100 != 2 {
		return nil, nil, fmt.Errorf("the server answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeed+1))
	if err == nil && len(body) > maxFeed {
		err = errors.New("the feed is too large")
	}
	return resp, bytes.TrimSpace(body), err
}

// Update fetches a feed's current articles.
func Update(ctx context.Context, f *library.Feed) (*Result, error) {
	resp, body, err := get(ctx, f.FeedURL, f.ETag, f.LastModified)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotModified {
		return &Result{NotModified: true}, nil
	}
	return read(resp, body, f.FeedURL)
}

func read(resp *http.Response, body []byte, link string) (*Result, error) {
	r, err := Parse(body, link)
	if err != nil {
		return nil, err
	}
	r.Feed.ETag = resp.Header.Get("ETag")
	r.Feed.LastModified = resp.Header.Get("Last-Modified")
	return r, nil
}

// CheckURL returns an error that explains what's wrong with a feed address.
func CheckURL(link string) error {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%q is not a web address: it should look like https://example.com/feed.xml", link)
	}
	return nil
}

// Discover fetches the feed at link. If that's a web page, it follows the
// feeds the page names.
func Discover(ctx context.Context, link string) (*Result, error) {
	if err := CheckURL(link); err != nil {
		return nil, err
	}
	resp, body, err := get(ctx, link, "", "")
	if err != nil {
		return nil, err
	}
	if !isHTML(body) {
		return read(resp, body, link)
	}
	for _, l := range feedLinks(body, resp.Request.URL) {
		if resp, body, err := get(ctx, l, "", ""); err == nil && !isHTML(body) {
			if r, err := read(resp, body, l); err == nil {
				return r, nil
			}
		}
	}
	return nil, fmt.Errorf("%s is a web page that names no working feed", link)
}

func isHTML(body []byte) bool {
	head := strings.ToLower(string(body[:min(len(body), 512)]))
	return strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html")
}

func feedLinks(body []byte, base *url.URL) []string {
	var out []string
	z := xhtml.NewTokenizer(bytes.NewReader(body))
	for len(out) < 3 {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		if tt != xhtml.StartTagToken && tt != xhtml.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data != "link" {
			continue
		}
		a := map[string]string{}
		for _, at := range t.Attr {
			a[at.Key] = at.Val
		}
		kind := strings.ToLower(a["type"])
		if !strings.Contains(strings.ToLower(a["rel"]), "alternate") || (!strings.Contains(kind, "rss") && !strings.Contains(kind, "atom") && !strings.Contains(kind, "feed+json")) {
			continue
		}
		if u, err := base.Parse(a["href"]); err == nil {
			out = append(out, u.String())
		}
	}
	return out
}

// Parse reads a feed document that came from link.
func Parse(body []byte, link string) (*Result, error) {
	p, err := gofeed.NewParser().Parse(bytes.NewReader(bytes.TrimSpace(body)))
	if err != nil {
		return nil, fmt.Errorf("not a feed: %w", err)
	}
	base, _ := url.Parse(link)
	f := &library.Feed{
		Title:       Truncate(PlainText(p.Title), 256),
		Description: Truncate(PlainText(p.Description), 500),
		URL:         resolve(base, p.Link),
		FeedURL:     link,
		Author:      person(p.Authors),
	}
	if f.Title == "" {
		f.Title = base.Host
	}
	if f.URL == "" {
		f.URL = link
	}
	if f.Author == "" {
		f.Author = f.Title
	}
	r := &Result{Feed: f}
	now := library.Time{Time: time.Now().UTC()}
	for _, it := range p.Items {
		r.Entries = append(r.Entries, entry(it, f, base, now))
	}
	return r, nil
}

func resolve(base *url.URL, s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	u, err := base.Parse(s)
	if err != nil {
		return s
	}
	return u.String()
}

func person(ps []*gofeed.Person) string {
	var names []string
	for _, p := range ps {
		if p == nil {
			continue
		}
		if n := PlainText(p.Name); n != "" {
			names = append(names, n)
		} else if p.Email != "" {
			names = append(names, CleanLine(p.Email))
		}
	}
	return strings.Join(names, ", ")
}

func entry(it *gofeed.Item, f *library.Feed, base *url.URL, now library.Time) *library.Entry {
	link := resolve(base, it.Link)
	if link == "" && strings.HasPrefix(it.GUID, "http") {
		link = it.GUID
	}
	if link == "" && len(it.Enclosures) > 0 {
		link = resolve(base, it.Enclosures[0].URL)
	}
	src := it.Content
	if strings.TrimSpace(src) == "" {
		src = it.Description
	}
	e := &library.Entry{
		Title:       Truncate(PlainText(it.Title), 256),
		URL:         link,
		Author:      person(it.Authors),
		LastUpdated: now,
		Date:        now,
		Body:        ToMarkdown(src, link),
	}
	for _, t := range []*time.Time{it.PublishedParsed, it.UpdatedParsed} {
		if t != nil {
			e.Date = library.Time{Time: t.UTC()}
			break
		}
	}
	desc := it.Description
	if strings.TrimSpace(desc) == "" {
		desc = it.Content
	}
	e.Description = Truncate(PlainText(desc), 280)
	if e.Title == "" {
		e.Title = Truncate(e.Description, 50)
	}
	if e.Title == "" {
		e.Title = "Untitled"
	}
	if e.Author == "" {
		e.Author = f.Author
	}
	// Podcasts and videos: link to the file.
	for _, enc := range it.Enclosures {
		if enc == nil || enc.URL == "" || enc.URL == link || strings.Contains(e.Body, enc.URL) {
			continue
		}
		u := strings.NewReplacer("<", "%3C", ">", "%3E").Replace(resolve(base, enc.URL))
		if strings.HasPrefix(enc.Type, "image/") {
			if !strings.Contains(e.Body, "![") {
				e.Body = "![](<" + u + ">)\n\n" + e.Body
			}
		} else {
			e.Body += "\n\n[⬇ " + mediaName.ReplaceAllString(enc.Type, "") + " attachment](<" + u + ">)"
		}
	}
	e.Body = strings.TrimSpace(e.Body)
	return e
}

var mediaName = regexp.MustCompile(`/.*|[^a-zA-Z]`)
