// Package ui is the interface in the terminal.
package ui

import (
	"image"
	"image/color"
	"strings"

	"charm.land/bubbles/v2/textinput"

	"github.com/kyrenaios/gazetea/internal/render"
)

type (
	line  = render.Line
	span  = render.Span
	style = render.Style
)

// canvas is the screen being drawn: lines of styled text, with boxes over
// them.
type canvas struct {
	w, h  int
	lines []line
	urls  []string
	boxes []image.Rectangle // what covers the pictures
}

func newCanvas(w, h int) *canvas { return &canvas{w: w, h: h, lines: make([]line, h)} }

// put draws l at x, y, filling width cells. Spans without colors get fg
// and bg.
func (c *canvas) put(x, y, width int, l line, fg, bg color.Color) {
	if y < 0 || y >= c.h || width <= 0 {
		return
	}
	l = l.Truncate(width)
	out := make(line, 0, len(l)+1)
	for _, s := range l {
		if s.FG == nil {
			s.FG = fg
		}
		if s.BG == nil {
			s.BG = bg
		}
		out = append(out, s)
	}
	if pad := width - l.Width(); pad > 0 {
		out = append(out, span{Text: strings.Repeat(" ", pad), Style: style{BG: bg}})
	}
	c.lines[y] = c.lines[y].Overlay(x, out)
}

func (c *canvas) fill(r image.Rectangle, bg color.Color) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		c.put(r.Min.X, y, r.Dx(), nil, nil, bg)
	}
}

func (c *canvas) String() string {
	out := make([]string, c.h)
	for i, l := range c.lines {
		out[i] = l.Render(c.w, nil, nil, c.urls)
	}
	return strings.Join(out, "\n")
}

// subtract returns the parts of r that no box covers.
func subtract(r image.Rectangle, boxes []image.Rectangle) []image.Rectangle {
	parts := []image.Rectangle{r}
	for _, b := range boxes {
		var next []image.Rectangle
		for _, p := range parts {
			i := p.Intersect(b)
			if i.Empty() {
				next = append(next, p)
				continue
			}
			for _, q := range []image.Rectangle{
				{Min: p.Min, Max: image.Pt(p.Max.X, i.Min.Y)},
				{Min: image.Pt(p.Min.X, i.Max.Y), Max: p.Max},
				{Min: image.Pt(p.Min.X, i.Min.Y), Max: image.Pt(i.Min.X, i.Max.Y)},
				{Min: image.Pt(i.Max.X, i.Min.Y), Max: image.Pt(p.Max.X, i.Max.Y)},
			} {
				if !q.Empty() {
					next = append(next, q)
				}
			}
		}
		parts = next
	}
	return parts
}

// scrollbar draws a bar at column x showing where a view is in its content.
func (c *canvas) scrollbar(x, y, height, top, total int, fg, bg color.Color) {
	if total <= height || height < 1 {
		return
	}
	size := max(1, height*height/total)
	at := (height - size) * top / max(1, total-height)
	for i := range height {
		s := span{Text: " "}
		if i >= at && i < at+size {
			s.Text = "▐"
		}
		c.put(x, y+i, 1, line{s}, fg, bg)
	}
}

// inputLine shows a text input with its cursor, keeping the cursor in sight.
func inputLine(in *textinput.Model, width int, cursor style, focused bool) line {
	r := []rune(in.Value())
	pos := min(in.Position(), len(r))
	if !focused {
		return line{{Text: string(r)}}
	}
	at, after := " ", ""
	if pos < len(r) {
		at, after = string(r[pos]), string(r[pos+1:])
	}
	l := line{{Text: string(r[:pos])}, {Text: at, Style: cursor}, {Text: after}}
	if over := l[:2].Width() - width; over > 0 {
		l = l.Cut(over, over+width)
	}
	return l
}

func newInput() textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = 2000
	in.Focus()
	return in
}
