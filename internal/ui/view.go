package ui

import (
	"image"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/kyrenaios/gazetea/internal/render"
)

func itoa(n int) string { return strconv.Itoa(n) }

// roomy says whether the window is tall enough for more space between things.
func (m *Model) roomy() bool { return m.h >= 36 }

func (m *Model) View() tea.View {
	var v tea.View
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "gazetea"
	v.BackgroundColor = m.theme.Base[0]
	if m.w < 20 || m.h < 8 {
		v.Content = "Too small"
		return v
	}
	c := newCanvas(m.w, m.h)
	switch {
	case m.viewer != nil:
		m.drawViewer(c)
	case m.reader != nil:
		v.WindowTitle = render.Clean(m.reader.entry().Title) + " – gazetea"
		m.drawReader(c)
		m.drawHelpBar(c)
	default:
		m.drawBrowser(c)
		m.drawHelpBar(c)
	}
	if m.toast != "" {
		m.drawToast(c)
	}
	if m.dialog != nil {
		m.drawDialog(c)
	}
	switch {
	case m.viewer != nil:
		v.Images = m.viewerImages(c.boxes)
	case m.reader != nil:
		v.Images = m.readerImages(c.boxes)
	}
	v.Content = c.String()
	return v
}

// hints are pairs of a key and what it does.
var (
	browserHints = []string{"?", "help", "↵", "open", "/", "search", "v", "unread", "s", "sort", "a", "add", "U", "update", "q", "quit"}
	readerHints  = []string{"?", "help", "n/p", "next/prev", "f", "links", "i", "picture", "o", "open", "L", "later", "q", "back"}
	searchHints  = []string{"↵", "to the results", "Esc", "clear"}
	followHints  = []string{"↵", "open", "Esc", "cancel"}
	viewerHints  = []string{"n/p", "next/prev", "o", "open", "Esc", "close"}
)

// hintLine shows as many hints as fit.
func (s skin) hintLine(hints []string, room int) line {
	var l line
	for i := 0; i+1 < len(hints); i += 2 {
		more := append(l[:len(l):len(l)],
			span{Text: hints[i], Style: style{FG: s.accent, Bold: true}}, span{Text: " " + hints[i+1] + "   "})
		if more.Width()-3 > room {
			break
		}
		l = more
	}
	return l
}

func (m *Model) drawHelpBar(c *canvas) {
	s := newSkin(m.theme)
	bg := s.panel
	y := m.h - 1
	c.put(0, y, m.w, nil, s.dim, bg)
	var right line
	if u := m.update; u != nil {
		const size = 12
		done := size * u.done / max(1, u.total)
		right = line{
			{Text: "Updating "}, {Text: strings.Repeat("━", done), Style: style{FG: s.accent}},
			{Text: strings.Repeat("━", size-done), Style: style{FG: s.edge}},
			{Text: " " + itoa(u.done) + "/" + itoa(u.total) + "  "},
		}
		if right.Width() > m.w/2 {
			right = right[3:]
		}
	}
	room := m.w - 2 - right.Width()
	var l line
	switch r := m.reader; {
	case r != nil && r.following:
		l = append(line{{Text: "Link number: " + r.typed + "▏   ", Style: style{FG: s.text}}}, s.hintLine(followHints, room-20)...)
	case r != nil:
		l = s.hintLine(readerHints, room)
	case m.searching:
		l = s.hintLine(searchHints, room)
	default:
		l = s.hintLine(browserHints, room)
	}
	c.put(2, y, room, l, s.dim, bg)
	c.put(2+room, y, right.Width(), right, s.dim, bg)
}

func (m *Model) drawToast(c *canvas) {
	s := newSkin(m.theme)
	lines := render.Wrap(line{{Text: m.toast}}, min(56, m.w-8))
	if most := max(1, min(5, m.h-5)); len(lines) > most {
		lines = lines[:most]
	}
	w := 0
	for _, l := range lines {
		w = max(w, l.Width())
	}
	w += 5
	lines = append(append([]line{nil}, lines...), nil)
	r := image.Rect(0, 0, w, len(lines)).Add(image.Pt(m.w-w-2, m.h-len(lines)-2))
	bg := mix(s.panel, s.text, 0.16)
	for i, l := range lines {
		c.put(r.Min.X, r.Min.Y+i, w, append(line{{Text: "▎ ", Style: style{FG: s.accent}}}, l...), s.strong, bg)
	}
	c.boxes = append(c.boxes, r)
}
