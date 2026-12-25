// Package pics downloads pictures and finds out how to draw them.
package pics

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // the first frame
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/kyrenaios/gazetea/internal/feed"
)

const (
	maxBytes  = 20 << 20
	maxPixels = 60_000_000
	maxCache  = 300 << 20

	// ReaderSide and FullSide are the sizes to load pictures at, for an
	// article and for the full screen. Smaller ones use less memory and
	// get to the terminal faster.
	ReaderSide = 1200
	FullSide   = 2000
)

// Loader fetches pictures and keeps them in a folder.
type Loader struct {
	dir string
	sem chan struct{}
}

func NewLoader(dir string) *Loader {
	return &Loader{dir: dir, sem: make(chan struct{}, 6)}
}

func (l *Loader) path(link string) string {
	h := sha256.Sum256([]byte(link))
	return filepath.Join(l.dir, hex.EncodeToString(h[:16]))
}

// Load returns the picture at link, from the cache if it's there. Its longer
// side is made at most side pixels.
func (l *Loader) Load(ctx context.Context, link string, side int) (image.Image, error) {
	select {
	case l.sem <- struct{}{}:
		defer func() { <-l.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	path := l.path(link)
	if data, err := os.ReadFile(path); err == nil {
		if img, err := decode(data, side); err == nil {
			now := time.Now()
			_ = os.Chtimes(path, now, now) // Prune drops the oldest
			return img, nil
		}
	}
	data, err := download(ctx, link)
	if err != nil {
		return nil, err
	}
	img, err := decode(data, side)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(l.dir, 0o755); err == nil {
		if tmp, err := os.CreateTemp(l.dir, ".tmp-*"); err == nil {
			_, err = tmp.Write(data)
			if err2 := tmp.Close(); err == nil && err2 == nil {
				_ = os.Rename(tmp.Name(), path)
			}
			_ = os.Remove(tmp.Name())
		}
	}
	return img, nil
}

func download(ctx context.Context, link string) ([]byte, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("not a web address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", feed.UserAgent)
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif;q=0.9,*/*;q=0.1")
	resp, err := feed.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err == nil && len(data) > maxBytes {
		err = errors.New("the picture is too large")
	}
	return data, err
}

func decode(data []byte, side int) (image.Image, error) {
	// Look at the size first: a small file can hold a huge picture.
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if c.Width < 1 || c.Height < 1 || c.Width*c.Height > maxPixels {
		return nil, fmt.Errorf("the picture is %d×%d pixels", c.Width, c.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if m := max(w, h); m > side {
		w, h = max(1, w*side/m), max(1, h*side/m)
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	} else {
		draw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, draw.Src, nil)
	}
	return out, nil
}

// Prune deletes the pictures not used for longest when the cache is too big.
func (l *Loader) Prune() {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return
	}
	var files []os.FileInfo
	total := int64(0)
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() {
			files = append(files, fi)
			total += fi.Size()
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().Before(files[j].ModTime()) })
	for _, fi := range files {
		if total <= maxCache {
			return
		}
		if os.Remove(filepath.Join(l.dir, fi.Name())) == nil {
			total -= fi.Size()
		}
	}
}
