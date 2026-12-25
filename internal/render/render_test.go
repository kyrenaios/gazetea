package render

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/kyrenaios/gazetea/internal/library"
	"github.com/kyrenaios/gazetea/internal/theme"
)

func (l Line) text() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

func plain(ls []Line) string {
	var out []string
	for _, l := range ls {
		out = append(out, strings.TrimRight(l.text(), " "))
	}
	return strings.Join(out, "\n")
}

func opts(w int) Options {
	return Options{Width: w, Theme: theme.Find(theme.Load(""), "bulletty"), Base: "https://ex.com/a/", ImageRows: func(string, int) (int, int) { return 4, 2 }}
}

func TestWrap(t *testing.T) {
	for _, c := range []struct {
		in   string
		w    int
		want string
	}{
		{"the quick brown fox", 9, "the quick\nbrown fox"},
		{"abcdefghij", 4, "abcd\nefgh\nij"},
		{"a\nb", 9, "a\nb"},
		// No line may start with Chinese closing punctuation.
		{"世界正在傾訴，你聽見了嗎", 12, "世界正在傾\n訴，你聽見了\n嗎"},
		{"see 世界正在", 8, "see 世界\n正在"},
		{"", 5, ""},
	} {
		if got := plain(Wrap(Line{{Text: c.in}}, c.w)); got != c.want {
			t.Errorf("%q at %d:\n%s\nwant\n%s", c.in, c.w, got, c.want)
		}
	}
}

func TestCutAndOverlay(t *testing.T) {
	l := Line{{Text: "a世界b"}}
	if got := l.Cut(2, 6).text(); got != " 界b" {
		t.Errorf("cut %q", got)
	}
	if got := l.Overlay(1, Line{{Text: "X"}}).text(); got != "aX 界b" {
		t.Errorf("overlay %q", got)
	}
	if got := l.Truncate(4).text(); got != "a世…" {
		t.Errorf("truncate %q", got)
	}
}

func TestArticle(t *testing.T) {
	src := "# Head\n\nText *it* [link](b?x=1&amp;y=2) end.\n\n> quote\n\n1. one\n2. two\n   - deep\n\n```go\nfunc main() {}\n```\n\n| A | B |\n|---|--:|\n| 1 | 22 |\n\nNote[^1].\n\n[^1]: The note.\n"
	a := NewArticle(src, opts(40))
	got := plain(a.Lines)
	for _, want := range []string{"▍ Head", "Text it link end.", "▎ quote", "1. one", "2. two\n   • deep", "  func main() {}", "1 │ 22", "Note[1].", "[1] The note."} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if len(a.Links) != 1 || a.Links[0] != "https://ex.com/a/b?x=1&y=2" {
		t.Errorf("links %q", a.Links)
	}
}

func TestImages(t *testing.T) {
	src := "before ![pic](a.png) after\n\n<img class=\"x\" src=\"/b.jpg\" alt=\"two\" width=\"9\">\nCaption\n\n[![c](c.png)](https://big)\n\n<img src=\"/px.gif\" width=\"1\" height=\"1\">\n\n`<img src=\"no\">`"
	a := NewArticle(src, opts(30))
	var urls []string
	for _, im := range a.Images {
		urls = append(urls, im.URL)
		for i := range im.Rows {
			if a.Lines[im.Line+i].Width() != 0 {
				t.Errorf("text under %s", im.URL)
			}
		}
	}
	if got := strings.Join(urls, " "); got != "https://ex.com/a/a.png https://ex.com/b.jpg https://ex.com/a/c.png" {
		t.Errorf("images %s", got)
	}
	if got := plain(a.Lines); !strings.Contains(got, "Caption") || !strings.Contains(got, `<img src="no">`) {
		t.Errorf("text lost:\n%s", got)
	}
}

func TestHTMLLeftovers(t *testing.T) {
	a := NewArticle(`H<sub>2</sub>O <a class="x" href="https://l">go</a> <em>so</em><br>x < y <iframe src="https://www.youtube.com/embed/1"></iframe><table><tr><th>K</th></tr><tr><td>V</td></tr></table>`, opts(60))
	got := plain(a.Lines)
	for _, want := range []string{"H2O go so\nx < y", "▶ youtube.com", "K\n─"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if len(a.Links) != 2 {
		t.Errorf("links %q", a.Links)
	}
}

func TestNoEscapes(t *testing.T) {
	a := NewArticle("a\x1b]52;c;x\x07b [l](<https://x/\x1b]0;t\x07>)\n\n```\n\x1b[2J\n```", opts(30))
	for _, l := range a.Lines {
		out := l.Render(30, nil, nil, a.Links)
		if strings.Contains(out, "\x1b]52") || strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]0") {
			t.Errorf("an escape sequence got through: %q", out)
		}
	}
}

// TestLibrary lays out every article of the library in GAZETEA_TEST_LIBRARY.
func TestLibrary(t *testing.T) {
	dir := os.Getenv("GAZETEA_TEST_LIBRARY")
	if dir == "" {
		t.Skip("GAZETEA_TEST_LIBRARY not set")
	}
	l, err := library.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	left := regexp.MustCompile(`</?[a-z]+[ >]|\]\(http|!\[`)
	n, images := 0, 0
	for _, w := range []int{25, 80} {
		o := opts(w)
		for _, e := range l.Entries() {
			o.Base = e.URL
			a := NewArticle(e.Body, o)
			n++
			images += len(a.Images)
			for i, line := range a.Lines {
				if line.Width() > w {
					t.Errorf("%s line %d is %d cells wide at %d: %q", e.Path, i, line.Width(), w, line.text())
				}
				if m := left.FindString(line.text()); m != "" && w == 80 {
					t.Logf("leftover %q in %s: %.90q", m, e.Path[len(dir):], line.text())
				}
			}
		}
	}
	t.Logf("%d layouts, %d images", n, images)
}
