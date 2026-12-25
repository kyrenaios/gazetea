// Package library stores feeds and articles as plain files, in the layout
// bulletty uses: categories/<category>/<feed>/.feed.toml plus one Markdown
// file with a TOML header for each article.
package library

import (
	"strings"
	"time"
)

// Time is stored as an RFC 3339 string, as bulletty does, rather than as a
// TOML datetime.
type Time struct{ time.Time }

func (t Time) MarshalText() ([]byte, error) {
	return []byte(t.UTC().Format(time.RFC3339Nano)), nil
}

func (t *Time) UnmarshalText(b []byte) error {
	v, err := time.Parse(time.RFC3339Nano, string(b))
	t.Time = v
	return err
}

type Feed struct {
	Title        string `toml:"title"`
	Description  string `toml:"description"`
	URL          string `toml:"url"`
	FeedURL      string `toml:"feed_url"`
	Author       string `toml:"author"`
	Slug         string `toml:"slug"`
	LastUpdated  Time   `toml:"lastupdated"`
	ETag         string `toml:"etag,omitempty"`
	LastModified string `toml:"last_modified,omitempty"`
	// OriginalTitle is what the feed calls itself, set once the user renames
	// it.
	OriginalTitle string `toml:"original_title,omitempty"`
	// LastError is why the last update failed, empty when it worked.
	LastError string `toml:"last_error,omitempty"`

	Category string   `toml:"-"`
	Entries  []*Entry `toml:"-"` // newest first
	Unread   int      `toml:"-"`
}

// Is says whether name is the feed's title, or was before it was renamed.
func (f *Feed) Is(name string) bool { return name == f.Title || name == f.OriginalTitle }

type Entry struct {
	Title       string `toml:"title"`
	Description string `toml:"description"`
	Date        Time   `toml:"date"`
	URL         string `toml:"url"`
	Author      string `toml:"author"`
	// Text is always empty in the header: the article follows it. It's kept
	// because bulletty expects the key.
	Text        string `toml:"text"`
	LastUpdated Time   `toml:"lastupdated"`
	Seen        bool   `toml:"seen"`

	Body  string `toml:"-"`
	Path  string `toml:"-"`
	Feed  *Feed  `toml:"-"`
	Later bool   `toml:"-"`
}

type Category struct {
	Name  string // the directory's name
	Feeds []*Feed
}

func (c *Category) Title() string { return strings.TrimSpace(c.Name) }

func (c *Category) Unread() (n int) {
	for _, f := range c.Feeds {
		n += f.Unread
	}
	return n
}

type Appearance struct {
	TreeWidth   int    `toml:"main_screen_tree_width"`
	ReaderWidth int    `toml:"reader_width"` // percent of the screen
	Theme       string `toml:"theme"`
	// NewestFirst sorts feeds and categories by their newest article rather
	// than by name.
	NewestFirst bool     `toml:"feeds_newest_first"`
	Markdown    Markdown `toml:"markdown"`
}

type Markdown struct {
	InlineLinks bool `toml:"inline_links"`
}
