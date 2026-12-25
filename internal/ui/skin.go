package ui

import (
	"image/color"
	"math"
	"slices"

	"github.com/kyrenaios/gazetea/internal/theme"
)

// skin holds the colors of the interface. They're mixed from the theme's, as
// the grays of some themes are too close to each other, or even the same.
type skin struct {
	page, panel          color.Color // backgrounds: of the list, and of what's beside or over it
	strong, text         color.Color
	dim, faint           color.Color // text that matters less
	edge                 color.Color // lines and scrollbars
	accent, unread, warn color.Color
	tint                 color.Color // what colors the selection
}

func newSkin(t *theme.Theme) skin {
	b := t.Base
	s := skin{page: b[0], panel: b[1], edge: mix(b[5], b[0], 0.7), tint: b[8]}
	// Text has to be readable on all of these. The one selected on the panel
	// is the closest to the text, in most themes.
	on := []color.Color{s.page, s.panel, s.selected(s.page, true), s.selected(s.panel, true)}
	away := color.Color(color.White)
	if luminance(s.page) > 0.3 {
		away = color.Black
	}
	readable := func(c color.Color, least float64) color.Color {
		for range 30 {
			if !slices.ContainsFunc(on, func(bg color.Color) bool { return contrast(c, bg) < least }) {
				break
			}
			c = mix(c, away, 0.12)
		}
		return c
	}
	s.text = readable(b[5], 4.5)
	s.strong = readable(mix(s.text, away, 0.35), 5.5)
	s.dim = readable(mix(b[5], b[0], 0.2), 3.3)
	s.faint = readable(mix(b[5], b[0], 0.4), 2.5)
	s.accent = readable(b[8], 2.8)
	s.unread = readable(b[9], 2.8)
	s.warn = readable(b[10], 2.8)
	return s
}

// luminance and contrast are as in WCAG 2.
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	f := func(v uint32) float64 {
		x := float64(v) / 65535
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(b)
}

func contrast(a, b color.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// faded returns the colors for a panel that doesn't have the focus.
func (s skin) faded() skin {
	for _, c := range []*color.Color{&s.strong, &s.text, &s.dim, &s.faint, &s.edge, &s.accent, &s.unread, &s.warn} {
		*c = mix(*c, s.panel, 0.45)
	}
	return s
}

// selected returns the background of what's selected on bg.
func (s skin) selected(bg color.Color, focused bool) color.Color {
	if focused {
		return mix(bg, s.tint, 0.24)
	}
	return mix(bg, s.text, 0.10)
}

// mix returns a with the given share of b.
func mix(a, b color.Color, share float64) color.Color {
	r0, g0, b0, _ := a.RGBA()
	r1, g1, b1, _ := b.RGBA()
	at := func(x, y uint32) uint8 { return uint8((float64(x)*(1-share) + float64(y)*share) / 257) }
	return color.RGBA{at(r0, r1), at(g0, g1), at(b0, b1), 255}
}

// dim fades everything drawn so far into the background.
func (c *canvas) dim(bg color.Color) {
	for _, l := range c.lines {
		for i := range l {
			if l[i].FG != nil {
				l[i].FG = mix(l[i].FG, bg, 0.55)
			}
			if l[i].BG != nil {
				l[i].BG = mix(l[i].BG, bg, 0.55)
			}
		}
	}
}
