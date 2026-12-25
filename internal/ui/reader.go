package ui

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/kyrenaios/gazetea/internal/library"
	"github.com/kyrenaios/gazetea/internal/pics"
	"github.com/kyrenaios/gazetea/internal/render"
)

// reader shows one article.
type reader struct {
	entries []*library.Entry
	at      int
	art     *render.Article
	head    int // how many lines at the top aren't the article's own
	off     int // the first line in view
	width   int
	pending string // the first key of a chord

	// While following a link, labels holds the links in view and typed the
	// digits so far.
	following bool
	labels    []int
	typed     string
}

func (r *reader) entry() *library.Entry { return r.entries[r.at] }

func (m *Model) openReader(entries []*library.Entry, i int) tea.Cmd {
	m.reader = &reader{entries: entries}
	return m.show(i)
}

func (m *Model) show(i int) tea.Cmd {
	r := m.reader
	r.at, r.off, r.art = i, 0, nil
	r.following = false
	e := r.entry()
	m.pics = map[string]*picture{} // frees the last article's
	err := m.lib.SetSeen(e, true)
	m.layoutReader()
	return tea.Batch(m.fail(err), m.loadPictures())
}

func (m *Model) closeReader() {
	sel := m.reader.entry()
	m.reader = nil
	m.pics = map[string]*picture{}
	for i, e := range m.entries {
		if e == sel {
			m.sel = i
		}
	}
	m.refill()
}

func (m *Model) loadPictures() tea.Cmd {
	if m.cfg.Images == "off" {
		return nil
	}
	var cmds []tea.Cmd
	for _, im := range m.reader.art.Images {
		cmds = append(cmds, m.load(im.URL, im.URL, pics.ReaderSide))
	}
	return tea.Batch(cmds...)
}

// readerTop returns the first row of the article, under the bar and the line
// that shows how far it has been read.
func (m *Model) readerTop() int { return m.headRow() + 2 }

func (m *Model) readerHeight() int { return max(1, m.h-m.readerTop()-1) }

// readerLeft returns the first column of the article's side of the window. The
// tree stays beside it when there's enough room for both.
func (m *Model) readerLeft() int {
	if tw := m.treeWidth(); m.w-tw >= 80 {
		return tw
	}
	return 0
}

// layoutReader lays the open article out for the current size and theme.
func (m *Model) layoutReader() {
	r := m.reader
	if r == nil || m.w == 0 {
		return
	}
	e := r.entry()
	room := max(1, m.w-m.readerLeft()-4)
	width := max(min(30, room), min(room, m.w*m.lib.Appearance.ReaderWidth/100))
	a := render.NewArticle(e.Body, render.Options{
		Width: width, Theme: m.theme, Base: e.URL, InlineLinks: m.lib.Appearance.Markdown.InlineLinks,
		ImageRows: m.pictureBox,
	})
	sk := newSkin(m.theme)
	head := []line{nil}
	if m.roomy() {
		head = append(head, nil)
	}
	head = append(head, line{{Text: e.Feed.Title, Style: style{FG: sk.accent}}}.Truncate(width))
	head = append(head, render.Wrap(line{{Text: e.Title, Style: style{FG: sk.strong, Bold: true}}}, width)...)
	about := when(e.Date.Time) + " · " + readingTime(a.Lines)
	if e.Author != "" && !e.Feed.Is(e.Author) {
		about = e.Author + " · " + about
	}
	head = append(head, nil)
	head = append(head, render.Wrap(line{{Text: about, Style: style{FG: sk.dim}}}, width)...)
	a.Links = append(a.Links, e.URL)
	head = append(head, line{{Text: e.URL, Style: style{FG: sk.faint, Link: len(a.Links)}}}.Truncate(width))
	head = append(head, line{{Text: strings.Repeat("─", width), Style: style{FG: sk.edge}}}, nil)
	a.Lines = append(head, append(a.Lines, nil)...)
	for i := range a.Images {
		a.Images[i].Line += len(head)
	}
	old, oldWidth := r.art, r.width
	r.art, r.head, r.width = a, len(head), width
	if old != nil && oldWidth != width {
		// The same part of the article stays in view.
		r.off = r.off * len(a.Lines) / max(1, len(old.Lines))
	}
	m.scroll(0)
	r.label()
}

// readingTime estimates how long an article takes to read.
func readingTime(ls []line) string {
	words, wide := 0, 0
	for _, l := range ls {
		for _, s := range l {
			words += len(strings.Fields(s.Text))
			wide += render.Width(s.Text) - utf8.RuneCountInString(s.Text) // Chinese characters
		}
	}
	return itoa(max(1, words/230+max(0, wide)/400)) + " min read"
}

// pictureBox returns the size a picture is shown at. See
// [render.Options.ImageRows].
func (m *Model) pictureBox(link string, room int) (cols, rows int) {
	p := m.pics[link]
	if m.cfg.Images == "off" || (p != nil && p.err != nil) {
		return 0, 0
	}
	if p == nil || !p.done {
		return min(room, 20), 1 // a line that says it's loading
	}
	size := p.img.Bounds().Size()
	if size.X <= 3 || size.Y <= 3 {
		return 0, -1
	}
	full := max(size.X, size.Y) >= pics.ReaderSide // it was made smaller
	return m.fit(size, room, max(6, m.readerHeight()-2), full)
}

// fit returns the box for a picture in at most the given cells. It isn't
// made larger than its pixels unless grow is set.
func (m *Model) fit(size image.Point, maxCols, maxRows int, grow bool) (cols, rows int) {
	w, h := float64(size.X)/float64(m.cells.CellWidth), float64(size.Y)/float64(m.cells.CellHeight)
	scale := math.Min(float64(maxCols)/w, float64(maxRows)/h)
	if !grow {
		scale = math.Min(scale, 1)
	}
	at := func(v float64, most int) int { return max(1, min(int(math.Round(v*scale)), most)) }
	return at(w, maxCols), at(h, maxRows)
}

// pictureLoaded makes room for a picture. When it's above what's in view, the
// text in view stays where it is.
func (m *Model) pictureLoaded(link string) {
	r := m.reader
	if r == nil || r.art == nil {
		return
	}
	above, all := 0, 0
	for _, im := range r.art.Images {
		if im.URL == link {
			all++
			if im.Line < r.off {
				above++
			}
		}
	}
	if all == 0 {
		return
	}
	before := len(r.art.Lines)
	off := r.off
	m.layoutReader()
	r.off = off + (len(r.art.Lines)-before)*above/all
	m.scroll(0)
}

func (m *Model) scroll(d int) {
	r := m.reader
	r.off = max(0, min(r.off+d, len(r.art.Lines)-m.readerHeight()))
	if d != 0 {
		r.following = false
	}
}

func (m *Model) step(d int) tea.Cmd {
	r := m.reader
	if i := r.at + d; i >= 0 && i < len(r.entries) {
		return m.show(i)
	}
	if d > 0 {
		return m.say("This is the last article")
	}
	return m.say("This is the first article")
}

func (m *Model) readerKey(msg tea.KeyPressMsg) tea.Cmd {
	r := m.reader
	k := msg.String()
	if r.following {
		return m.followKey(k)
	}
	if r.pending == "g" {
		r.pending = ""
		if k == "g" {
			r.off = 0
		}
		return nil
	}
	page := m.readerHeight()
	switch k {
	case "esc", "q":
		m.closeReader()
	case "j", "down":
		m.scroll(1)
	case "k", "up":
		m.scroll(-1)
	case "ctrl+d":
		m.scroll(page / 2)
	case "ctrl+u":
		m.scroll(-page / 2)
	case "ctrl+f", "pgdown":
		m.scroll(page - 2)
	case "ctrl+b", "pgup", "shift+space":
		m.scroll(2 - page)
	case "space":
		if r.off >= len(r.art.Lines)-page {
			return m.step(1)
		}
		m.scroll(page - 2)
	case "g":
		r.pending = "g"
	case "home":
		r.off = 0
	case "G", "end":
		m.scroll(len(r.art.Lines))
	case "n":
		return m.step(1)
	case "p":
		return m.step(-1)
	case "o":
		return m.open(r.entry().URL)
	case "y":
		return m.copy(r.entry().URL)
	case "L":
		return m.toggleLater(r.entry())
	case "r":
		if err := m.lib.SetSeen(r.entry(), !r.entry().Seen); err != nil {
			return m.fail(err)
		}
		if r.entry().Seen {
			return m.say("Marked read")
		}
		return m.say("Marked unread")
	case "f":
		r.following, r.typed = true, ""
		r.label()
		if len(r.labels) == 0 {
			r.following = false
			return m.say("No links in view")
		}
	case "i":
		return m.openViewer()
	case "<", ">":
		d := 2
		if k == "<" {
			d = -2
		}
		m.lib.Appearance.ReaderWidth = max(20, min(m.lib.Appearance.ReaderWidth+d, 100))
		m.layoutReader()
		return m.fail(m.lib.SaveAppearance())
	case "t":
		m.dialog = newThemeDialog(m)
	case "?":
		m.dialog = m.newHelp()
	}
	return nil
}

// visible calls f for the lines in view.
func (r *reader) visible(height int, f func(y int, l line)) {
	for y := range height {
		if i := r.off + y; i < len(r.art.Lines) {
			f(y, r.art.Lines[i])
		}
	}
}

func (r *reader) label() {
	if !r.following {
		return
	}
	r.labels = nil
	seen := map[int]bool{}
	// The labels are for a screen at most this tall.
	r.visible(1000, func(_ int, l line) {
		for _, s := range l {
			if s.Link > 0 && !seen[s.Link] {
				seen[s.Link] = true
				r.labels = append(r.labels, s.Link)
			}
		}
	})
}

func (m *Model) followKey(k string) tea.Cmd {
	r := m.reader
	follow := func(i int) tea.Cmd {
		r.following = false
		return m.open(r.art.Links[r.labels[i-1]-1])
	}
	switch {
	case k == "esc", k == "q", k == "f":
		r.following = false
	case k == "backspace":
		if r.typed != "" {
			r.typed = r.typed[:len(r.typed)-1]
		}
	case k == "enter":
		if i, err := strconv.Atoi(r.typed); err == nil && i >= 1 && i <= len(r.labels) {
			return follow(i)
		}
	case len(k) == 1 && k[0] >= '0' && k[0] <= '9':
		typed := r.typed + k
		i, _ := strconv.Atoi(typed)
		if i < 1 || i > len(r.labels) {
			return nil
		}
		r.typed = typed
		if i*10 > len(r.labels) { // no longer label starts with it
			return follow(i)
		}
	}
	return nil
}

func (m *Model) readerX() int {
	left := m.readerLeft()
	return left + (m.w-left-m.reader.width)/2
}

func (m *Model) readerMouse(at image.Point, wheel int) tea.Cmd {
	r := m.reader
	if wheel != 0 {
		m.scroll(3 * wheel)
		return nil
	}
	if at.X < m.readerLeft() {
		switch {
		case at.Y == m.headRow():
			return m.toggleSort()
		case m.treeNodeAt(at) >= 0:
			m.closeReader()
			return m.browserMouse(at, 0)
		}
		return nil
	}
	i, x := r.off+at.Y-m.readerTop(), at.X-m.readerX()
	if at.Y < m.readerTop() || at.Y >= m.readerTop()+m.readerHeight() || i >= len(r.art.Lines) || x < 0 {
		return nil
	}
	for n, im := range r.art.Images {
		if image.Pt(x, i).In(image.Rect(im.Col, im.Line, im.Col+im.Cols, im.Line+im.Rows)) {
			return m.openViewerAt(n)
		}
	}
	for _, s := range r.art.Lines[i] {
		w := render.Width(s.Text)
		if x < w {
			if s.Link > 0 {
				return m.open(r.art.Links[s.Link-1])
			}
			return nil
		}
		x -= w
	}
	return nil
}

func (m *Model) drawReader(c *canvas) {
	r := m.reader
	th, s := m.theme.Base, newSkin(m.theme)
	bg := s.page
	left, top := m.readerLeft(), m.readerTop()
	pane := m.w - left
	e := r.entry()
	h := m.readerHeight()
	c.urls = r.art.Links

	percent := 100
	if most := len(r.art.Lines) - h; most > 0 {
		percent = 100 * r.off / most
	}
	right := fmt.Sprintf("  %d/%d · %d%%  ", r.at+1, len(r.entries), percent)
	if e.Later {
		right = "  \uf02e" + right
	}
	rw := render.Width(right)
	c.fill(image.Rect(left, 0, m.w, m.h), bg)
	if left > 0 {
		m.drawTree(c, s.faded())
	}
	bar := line{{Text: "  \uf09e  ", Style: style{FG: s.accent}}, {Text: e.Feed.Title, Style: style{FG: s.text, Bold: true}}}
	if r.off >= r.head-3 { // the title is out of view
		bar = append(bar, span{Text: " · " + e.Title})
	}
	c.put(left, top-2, pane-rw, bar, s.dim, bg)
	c.put(m.w-rw, top-2, rw, line{{Text: right}}, s.dim, bg)
	read := pane * percent / 100
	if len(r.art.Lines) <= h {
		read = 0 // all of it is in view
	}
	c.put(left, top-1, read, line{{Text: strings.Repeat("━", read), Style: style{FG: s.accent}}}, nil, bg)
	c.put(left+read, top-1, pane-read, line{{Text: strings.Repeat("─", pane-read)}}, s.edge, bg)
	x := m.readerX()
	var labels map[int]string
	if r.following {
		r.labelVisible(h)
		labels = map[int]string{}
		for i, n := range r.labels {
			if s := itoa(i + 1); strings.HasPrefix(s, r.typed) {
				labels[n] = s
			}
		}
	}
	r.visible(h, func(y int, l line) {
		at := 0
		out := l
		for _, s := range l {
			if t := labels[s.Link]; t != "" {
				out = out.Overlay(at, line{{Text: t, Style: style{FG: th[0], BG: th[9], Bold: true}}})
				delete(labels, s.Link)
			}
			at += render.Width(s.Text)
		}
		c.put(x, y+top, max(r.width, out.Width()), out, th[5], bg)
	})
	for _, im := range r.art.Images {
		if p := m.pics[im.URL]; p == nil || !p.done {
			if y := im.Line - r.off; y >= 0 && y < h {
				c.put(x+im.Col, y+top, im.Cols, line{{Text: "Loading picture…", Style: style{Italic: true}}}, s.faint, bg)
			}
		}
	}
	c.scrollbar(m.w-1, top, h, r.off, len(r.art.Lines), s.edge, bg)
}

// labelVisible numbers only the links in the first h lines in view.
func (r *reader) labelVisible(h int) {
	r.label()
	in := map[int]bool{}
	r.visible(h, func(_ int, l line) {
		for _, s := range l {
			in[s.Link] = true
		}
	})
	n := 0
	for _, l := range r.labels {
		if in[l] {
			r.labels[n] = l
			n++
		}
	}
	r.labels = r.labels[:n]
}

// readerImages returns the pictures in view.
func (m *Model) readerImages(boxes []image.Rectangle) []tea.Image {
	r := m.reader
	view := image.Rect(m.readerLeft(), m.readerTop(), m.w-1, m.readerTop()+m.readerHeight())
	var out []tea.Image
	for i, im := range r.art.Images {
		p := m.pics[im.URL]
		if p == nil || p.img == nil {
			continue
		}
		box := image.Rect(0, 0, im.Cols, im.Rows).Add(image.Pt(m.readerX()+im.Col, m.readerTop()+im.Line-r.off))
		if !box.Overlaps(view) {
			continue
		}
		out = append(out, m.clipped(fmt.Sprintf("%d:%d:%s", m.epoch, i, im.URL), p.img, box, view, boxes)...)
	}
	return out
}

func (m *Model) clipped(key string, img image.Image, box, view image.Rectangle, boxes []image.Rectangle) []tea.Image {
	var out []tea.Image
	for _, part := range subtract(box.Intersect(view), boxes) {
		out = append(out, tea.Image{
			Image: img, Key: key, X: box.Min.X, Y: box.Min.Y, Width: box.Dx(), Height: box.Dy(), Clip: &part,
		})
	}
	return out
}

// viewer shows one picture of the article on the whole screen.
type viewer struct{ at int }

func fullKey(link string) string { return "full:" + link }

func (m *Model) openViewer() tea.Cmd {
	r := m.reader
	for i, im := range r.art.Images {
		if im.Line+im.Rows > r.off && im.Line < r.off+m.readerHeight() {
			return m.openViewerAt(i)
		}
	}
	return m.say("No pictures in view")
}

func (m *Model) openViewerAt(i int) tea.Cmd {
	m.closeViewer()
	m.viewer = &viewer{i}
	link := m.reader.art.Images[i].URL
	return m.load(fullKey(link), link, pics.FullSide)
}

func (m *Model) closeViewer() {
	if m.viewer != nil {
		if im := m.viewed(); im != nil {
			delete(m.pics, fullKey(im.URL))
		}
	}
	m.viewer = nil
}

func (m *Model) viewed() *render.Image {
	if ims := m.reader.art.Images; m.viewer.at < len(ims) {
		return &ims[m.viewer.at]
	}
	return nil
}

func (m *Model) viewerStep(d int) tea.Cmd {
	i := m.viewer.at + d
	if i < 0 || i >= len(m.reader.art.Images) {
		return nil
	}
	return m.openViewerAt(i)
}

func (m *Model) viewerKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q", "i", "enter":
		m.closeViewer()
	case "n", "l", "j", "right", "down", "space":
		return m.viewerStep(1)
	case "p", "h", "k", "left", "up":
		return m.viewerStep(-1)
	case "o":
		if im := m.viewed(); im != nil {
			return m.open(im.URL)
		}
	case "y":
		if im := m.viewed(); im != nil {
			return m.copy(im.URL)
		}
	}
	return nil
}

func (m *Model) drawViewer(c *canvas) {
	th := m.theme.Base
	c.fill(image.Rect(0, 0, m.w, m.h), th[0])
	im := m.viewed()
	if im == nil {
		return
	}
	p := m.pics[fullKey(im.URL)]
	if p == nil || !p.done || p.err != nil {
		text := "Loading picture…"
		if p != nil && p.err != nil {
			text = "The picture could not be loaded: " + p.err.Error()
		}
		c.put(0, m.h/2, m.w, line{{Text: "  " + text}}, th[4], th[0])
	}
	k := newSkin(m.theme)
	right := append(line{{Text: fmt.Sprintf("  %d/%d   ", m.viewer.at+1, len(m.reader.art.Images))}}, k.hintLine(viewerHints, m.w-20)...)
	rw := min(right.Width(), m.w)
	c.put(0, m.h-1, m.w-rw, line{{Text: "  " + im.Alt, Style: style{Italic: true}}}, k.text, k.panel)
	c.put(m.w-rw, m.h-1, rw, right, k.dim, k.panel)
}

func (m *Model) viewerImages(boxes []image.Rectangle) []tea.Image {
	im := m.viewed()
	if im == nil {
		return nil
	}
	p := m.pics[fullKey(im.URL)]
	if p == nil || p.img == nil {
		return nil
	}
	view := image.Rect(0, 0, m.w, m.h-1)
	cols, rows := m.fit(p.img.Bounds().Size(), view.Dx(), view.Dy(), true)
	box := image.Rect(0, 0, cols, rows).Add(image.Pt((view.Dx()-cols)/2, (view.Dy()-rows)/2))
	return m.clipped(fmt.Sprintf("%d:full:%s", m.epoch, im.URL), p.img, box, view, boxes)
}
