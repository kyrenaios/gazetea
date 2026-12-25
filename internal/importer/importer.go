// Package importer brings in subscriptions from bulletty and OPML files.
package importer

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/net/html/charset"

	"github.com/kyrenaios/gazetea/internal/config"
	"github.com/kyrenaios/gazetea/internal/feed"
	"github.com/kyrenaios/gazetea/internal/library"
)

// FindBulletty returns the path of the user's bulletty library, or "".
func FindBulletty() string {
	path := config.BullettyData()
	if data, err := os.ReadFile(config.BullettyConfig()); err == nil {
		var c struct {
			DataPath string `toml:"datapath"`
		}
		if toml.Unmarshal(data, &c) == nil && c.DataPath != "" {
			path = config.ExpandHome(c.DataPath)
		}
	}
	if checkBulletty(path) != nil {
		return ""
	}
	return path
}

func checkBulletty(path string) error {
	if st, err := os.Stat(filepath.Join(path, "categories")); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a bulletty library: it has no categories folder", path)
	}
	return nil
}

type Summary struct {
	Feeds, Articles, Later int
	// Known is how many feeds were there already.
	Known int
}

func (s Summary) String() string {
	out := fmt.Sprintf("%s and %s imported", plural(s.Feeds, "feed"), plural(s.Articles, "article"))
	if s.Known > 0 {
		out += fmt.Sprintf(", %s already here", plural(s.Known, "feed"))
	}
	return out
}

func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

// Bulletty copies feeds from the bulletty library at path, which it only
// reads. Unless feedsOnly is set, it also copies articles with their read
// state, Read Later, and, into a library without feeds, the theme and widths.
func Bulletty(l *library.Library, path string, feedsOnly bool) (Summary, error) {
	var s Summary
	if err := checkBulletty(path); err != nil {
		return s, err
	}
	a, _ := filepath.EvalSymlinks(path)
	if b, _ := filepath.EvalSymlinks(l.Path); a == b {
		return s, errors.New("that's gazetea's own library")
	}
	src, err := library.Open(path)
	if err != nil {
		return s, err
	}
	fresh := len(l.Categories) == 0
	for f := range src.Feeds() {
		if f.FeedURL == "" {
			continue
		}
		dst := l.FindFeedURL(f.FeedURL)
		if dst == nil {
			dst = &library.Feed{
				Title: f.Title, Description: f.Description, URL: f.URL, FeedURL: f.FeedURL, Author: f.Author, Slug: f.Slug,
			}
			if err := l.AddFeed(dst, strings.TrimSpace(f.Category)); err != nil {
				return s, err
			}
			s.Feeds++
		} else {
			s.Known++
		}
		if feedsOnly {
			continue
		}
		var copies []*library.Entry
		for _, e := range f.Entries {
			c := *e
			c.Later = false
			copies = append(copies, &c)
		}
		n, err := l.AddEntries(dst, copies)
		s.Articles += n
		if err != nil {
			return s, err
		}
	}
	if feedsOnly {
		return s, nil
	}
	later := src.Later()
	for i := len(later) - 1; i >= 0; i-- {
		if e := match(l, later[i]); e != nil && !e.Later {
			if err := l.SetLater(e, true); err != nil {
				return s, err
			}
			s.Later++
		}
	}
	if fresh {
		l.Appearance = src.Appearance
		return s, l.SaveAppearance()
	}
	return s, nil
}

func match(l *library.Library, e *library.Entry) *library.Entry {
	f := l.FindFeedURL(e.Feed.FeedURL)
	if f == nil {
		return nil
	}
	for _, c := range f.Entries {
		if c.URL == e.URL && c.Title == e.Title && c.Date.Equal(e.Date.Time) {
			return c
		}
	}
	return nil
}

type outline struct {
	Text     string    `xml:"text,attr"`
	Title    string    `xml:"title,attr,omitempty"`
	Desc     string    `xml:"description,attr,omitempty"`
	Type     string    `xml:"type,attr,omitempty"`
	XMLURL   string    `xml:"xmlUrl,attr,omitempty"`
	HTMLURL  string    `xml:"htmlUrl,attr,omitempty"`
	Outlines []outline `xml:"outline"`
}

type opml struct {
	XMLName  xml.Name  `xml:"opml"`
	Version  string    `xml:"version,attr"`
	Title    string    `xml:"head>title"`
	Outlines []outline `xml:"body>outline"`
}

// OPML subscribes to the feeds in an OPML file. Their articles come with the
// next update.
func OPML(l *library.Library, path string) (Summary, error) {
	var s Summary
	file, err := os.Open(path)
	if err != nil {
		return s, err
	}
	defer file.Close()
	var doc opml
	dec := xml.NewDecoder(file)
	dec.Strict = false
	dec.CharsetReader = charset.NewReaderLabel
	if err := dec.Decode(&doc); err != nil {
		return s, fmt.Errorf("%s is not an OPML file: %w", path, err)
	}
	var walk func(os []outline, category string) error
	walk = func(os []outline, category string) error {
		for _, o := range os {
			name := feed.CleanLine(o.Title)
			if name == "" {
				name = feed.CleanLine(o.Text)
			}
			if o.XMLURL == "" {
				if name == "" {
					name = category
				}
				if err := walk(o.Outlines, name); err != nil {
					return err
				}
				continue
			}
			link := strings.TrimSpace(o.XMLURL)
			if feed.CheckURL(link) != nil {
				continue
			}
			if l.FindFeedURL(link) != nil {
				s.Known++
				continue
			}
			if name == "" {
				name = link
			}
			f := &library.Feed{Title: name, Author: name, Description: feed.CleanLine(o.Desc), URL: o.HTMLURL, FeedURL: link}
			if f.URL == "" {
				f.URL = link
			}
			if err := l.AddFeed(f, category); err != nil {
				return err
			}
			s.Feeds++
		}
		return nil
	}
	return s, walk(doc.Outlines, library.DefaultCategory)
}

// ExportOPML writes all subscriptions to an OPML file.
func ExportOPML(l *library.Library, path string) error {
	doc := opml{Version: "2.0", Title: "gazetea subscriptions"}
	for _, c := range l.Categories {
		o := outline{Text: c.Title(), Title: c.Title()}
		for _, f := range c.Feeds {
			o.Outlines = append(o.Outlines, outline{
				Text: f.Title, Title: f.Title, Desc: f.Description, Type: "rss", XMLURL: f.FeedURL, HTMLURL: f.URL,
			})
		}
		doc.Outlines = append(doc.Outlines, o)
	}
	data, err := xml.MarshalIndent(doc, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append([]byte(xml.Header), append(data, '\n')...), 0o644)
}
