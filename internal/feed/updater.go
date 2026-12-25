package feed

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/kyrenaios/gazetea/internal/library"
)

const (
	maxParallel = 16
	// recent is how long a feed counts as up to date.
	recent = 5 * time.Minute
)

// Done tells about one feed of an update.
type Done struct {
	Feed    *library.Feed
	Skipped bool
	Result  *Result
	Err     error
}

// UpdateAll fetches feeds in the background and sends each outcome, then
// closes the channel. Give the outcomes to [Apply]. Feeds checked in the last
// few minutes are skipped unless force is set.
func UpdateAll(ctx context.Context, feeds []*library.Feed, parallel, force bool) <-chan Done {
	n := 1
	if parallel {
		n = maxParallel
	}
	out := make(chan Done, len(feeds))
	sem := make(chan struct{}, n)
	var wg sync.WaitGroup
	for _, f := range feeds {
		if !force && time.Since(f.LastUpdated.Time) < recent {
			out <- Done{Feed: f, Skipped: true}
			continue
		}
		// The caller goes on using the feed, so work on a copy.
		snapshot := library.Feed{FeedURL: f.FeedURL, ETag: f.ETag, LastModified: f.LastModified}
		if len(f.Entries) == 0 {
			// Nothing is stored, so ask for everything.
			snapshot.ETag, snapshot.LastModified = "", ""
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			r, err := Update(ctx, &snapshot)
			out <- Done{Feed: f, Result: r, Err: err}
		})
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

// Apply stores what an update brought and returns the number of new articles.
func Apply(l *library.Library, d Done) (int, error) {
	if d.Skipped {
		return 0, nil
	}
	f, added, err := d.Feed, 0, d.Err
	if err == nil && !d.Result.NotModified {
		added, err = l.AddEntries(f, d.Result.Entries)
		if err == nil {
			f.ETag, f.LastModified = d.Result.Feed.ETag, d.Result.Feed.LastModified
		}
	}
	if err != nil {
		slog.Error("feed not updated", "feed", f.FeedURL, "err", err)
		f.LastError = CleanLine(err.Error())
	} else {
		f.LastError = ""
		f.LastUpdated = library.Time{Time: time.Now().UTC()}
	}
	if err2 := l.SaveFeed(f); err == nil {
		err = err2
	}
	return added, err
}
