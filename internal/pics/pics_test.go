package pics

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLoad(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/big.png" {
			_, _ = w.Write([]byte("<svg/>"))
			return
		}
		var b bytes.Buffer
		_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 3200, 100)))
		_, _ = w.Write(b.Bytes())
	}))
	defer srv.Close()
	l := NewLoader(t.TempDir())
	for range 2 {
		img, err := l.Load(context.Background(), srv.URL+"/big.png", 1600)
		if err != nil || img.Bounds().Dx() != 1600 || img.Bounds().Dy() != 50 {
			t.Fatalf("%v, %v", img, err)
		}
	}
	if hits != 1 {
		t.Errorf("downloaded %d times", hits)
	}
	for _, u := range []string{srv.URL + "/a.svg", "file:///etc/passwd"} {
		if _, err := l.Load(context.Background(), u, 9); err == nil {
			t.Errorf("%s loaded", u)
		}
	}
}

func TestChoose(t *testing.T) {
	const auto, kitty, half = tea.ImageProtocolAuto, tea.ImageProtocolKitty, tea.ImageProtocolHalfBlocks
	for _, c := range []struct {
		in      tea.ImageProtocol
		name    string
		tmux    bool
		blocked bool
		want    tea.ImageProtocol
		warn    bool
	}{
		{auto, "st-graphics(0.9.3)", true, false, kitty, false},
		{auto, "st-graphics(0.9.3)", true, true, half, true},
		{auto, "st-graphics(0.9.3)", false, true, kitty, false},
		{auto, "", false, false, auto, false},
		{auto, "foot(1.2)", true, true, auto, false},
		{kitty, "", true, true, half, true},
	} {
		got, warn := choose(c.in, c.name, c.tmux, func() bool { return c.blocked })
		if got != c.want || (warn != "") != c.warn {
			t.Errorf("%+v: %v, %q", c, got, warn)
		}
	}
	if n := parseName("\x1bP>|st-graphics(0.9.3)\x1b\\\x1b[?62;4c"); n != "st-graphics(0.9.3)" {
		t.Errorf("name %q", n)
	}
}
