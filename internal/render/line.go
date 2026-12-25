// Package render lays out text for the terminal: styled lines, wrapping that
// knows about Chinese and Japanese, and articles in Markdown.
package render

import (
	"image/color"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// Style is how a span looks. A nil color means the line's own.
type Style struct {
	FG, BG                                 color.Color
	Bold, Italic, Underline, Strike, Faint bool
	// Link is the number of the link the span belongs to, from 1. 0 is none.
	Link int
}

type Span struct {
	Text string
	Style
}

// Line is one line of styled text.
type Line []Span

func Width(s string) int { return ansi.StringWidth(s) }

func (l Line) Width() (w int) {
	for _, s := range l {
		w += Width(s.Text)
	}
	return w
}

// Clean drops control characters, so text from a feed can't send commands to
// the terminal. Tabs become spaces.
func Clean(s string) string {
	bad := func(r rune) bool {
		return unicode.IsControl(r) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x10eeee
	}
	if strings.IndexFunc(s, bad) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if bad(r) {
			return -1
		}
		return r
	}, s)
}

// Render returns the line as a terminal string exactly width cells wide.
// urls holds the addresses of the links, the first being link 1.
func (l Line) Render(width int, fg, bg color.Color, urls []string) string {
	l = l.Cut(0, width)
	var b strings.Builder
	for _, s := range l {
		if s.Text == "" {
			continue
		}
		st := lipgloss.NewStyle().Foreground(fg).Background(bg).
			Bold(s.Bold).Italic(s.Italic).Underline(s.Underline).Strikethrough(s.Strike).Faint(s.Faint)
		if s.FG != nil {
			st = st.Foreground(s.FG)
		}
		if s.BG != nil {
			st = st.Background(s.BG)
		}
		if s.Underline {
			// Without this, lipgloss doesn't underline the spaces.
			st = st.UnderlineSpaces(true)
		}
		if s.Link > 0 && s.Link <= len(urls) {
			st = st.Hyperlink(Clean(urls[s.Link-1]))
		}
		b.WriteString(st.Render(Clean(s.Text)))
	}
	if pad := width - l.Width(); pad > 0 {
		b.WriteString(lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad)))
	}
	return b.String()
}

// Cut returns the cells from x0 up to x1. A wide character cut in half
// becomes a space.
func (l Line) Cut(x0, x1 int) Line {
	var out Line
	x := 0
	for _, s := range l {
		w := Width(s.Text)
		if x+w <= x0 {
			x += w
			continue
		}
		if x >= x1 {
			break
		}
		if x >= x0 && x+w <= x1 {
			out = append(out, s)
			x += w
			continue
		}
		var b strings.Builder
		for rest, state := s.Text, -1; rest != ""; {
			var c string
			c, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
			cw := Width(c)
			switch {
			case x >= x0 && x+cw <= x1:
				b.WriteString(c)
			case cw > 1 && x < x1 && x+cw > x0:
				b.WriteString(strings.Repeat(" ", min(x+cw, x1)-max(x, x0)))
			}
			x += cw
		}
		if b.Len() > 0 {
			out = append(out, Span{b.String(), s.Style})
		}
	}
	return out
}

// Overlay puts o over the line at column x.
func (l Line) Overlay(x int, o Line) Line {
	out := append(Line{}, l.Cut(0, x)...)
	if pad := x - out.Width(); pad > 0 {
		out = append(out, Span{Text: strings.Repeat(" ", pad)})
	}
	out = append(out, o...)
	return append(out, l.Cut(x+o.Width(), 1<<30)...)
}

// Truncate shortens the line to width cells, ending it with … if it's longer.
func (l Line) Truncate(width int) Line {
	if l.Width() <= width {
		return l
	}
	if width < 1 {
		return nil
	}
	out := l.Cut(0, width-1)
	var st Style
	if len(out) > 0 {
		st = out[len(out)-1].Style
	}
	return append(out, Span{"…", st})
}

type cluster struct {
	text  string
	style int
	width int
	brk   int // how a line may break after it
	space bool
}

// Wrap breaks text into lines of at most width cells. Newlines in it are kept.
func Wrap(text Line, width int) []Line {
	width = max(width, 1)
	var full strings.Builder
	var ends []int
	for i := range text {
		// Clean drops newlines, which are breaks here.
		parts := strings.Split(text[i].Text, "\n")
		for j := range parts {
			parts[j] = Clean(parts[j])
		}
		full.WriteString(strings.Join(parts, "\n"))
		ends = append(ends, full.Len())
	}
	var cs []cluster
	pos, st := 0, 0
	for rest, state := full.String(), -1; rest != ""; {
		var c string
		var bounds int
		c, rest, bounds, state = uniseg.StepString(rest, state)
		for st < len(ends)-1 && pos >= ends[st] {
			st++
		}
		pos += len(c)
		k := cluster{text: c, style: st, width: Width(c), brk: bounds & uniseg.MaskLine, space: c == " "}
		if c == "\n" {
			k.text, k.width, k.brk = "", 0, uniseg.LineMustBreak
		} else if rest == "" {
			k.brk = uniseg.LineDontBreak
		}
		cs = append(cs, k)
	}

	var lines []Line
	emit := func(cs []cluster) {
		for len(cs) > 0 && (cs[len(cs)-1].space || cs[len(cs)-1].text == "") {
			cs = cs[:len(cs)-1]
		}
		var l Line
		for i := 0; i < len(cs); {
			j := i
			var b strings.Builder
			for ; j < len(cs) && cs[j].style == cs[i].style; j++ {
				b.WriteString(cs[j].text)
			}
			l = append(l, Span{b.String(), text[cs[i].style].Style})
			i = j
		}
		lines = append(lines, l)
	}
	start, w, lastBreak := 0, 0, -1
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		for w+c.width > width && !c.space && i > start {
			end := i
			if lastBreak > start {
				end = lastBreak
			}
			emit(cs[start:end])
			start, lastBreak = end, -1
			for start < i && cs[start].space {
				start++
			}
			w = 0
			for _, d := range cs[start:i] {
				w += d.width
			}
		}
		w += c.width
		switch c.brk {
		case uniseg.LineCanBreak:
			lastBreak = i + 1
		case uniseg.LineMustBreak:
			emit(cs[start : i+1])
			start, w, lastBreak = i+1, 0, -1
		}
	}
	if start < len(cs) || len(lines) == 0 {
		emit(cs[start:])
	}
	return lines
}
