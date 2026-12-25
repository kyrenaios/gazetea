package ui

import (
	"image"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/kyrenaios/gazetea/internal/library"
	"github.com/kyrenaios/gazetea/internal/render"
)

type nodeKind int

const (
	nodeAll nodeKind = iota
	nodeLater
	nodeCategory
	nodeFeed
	nodeGap
)

type node struct {
	kind nodeKind
	cat  *library.Category
	feed *library.Feed
}

// browser is the main screen: the tree of feeds and the list of articles.
type browser struct {
	tree             []node
	treeSel, treeTop int
	inList           bool // whether the list has the focus

	entries      []*library.Entry
	sel, top     int
	unreadOnly   bool
	query        textinput.Model
	searching    bool
	searchText   map[*library.Entry]string
	lastSelected node
}

// rebuild reads the tree and list from the library again, keeping what's
// selected.
func (m *Model) rebuild() {
	var was node
	if len(m.tree) > 0 {
		was = m.tree[m.treeSel]
	}
	m.tree = []node{{kind: nodeAll}, {kind: nodeLater}}
	for _, g := range m.sorted() {
		if len(g.feeds) == 0 {
			continue
		}
		m.tree = append(m.tree, node{kind: nodeGap}, node{kind: nodeCategory, cat: g.cat})
		for _, f := range g.feeds {
			m.tree = append(m.tree, node{kind: nodeFeed, cat: g.cat, feed: f})
		}
	}
	m.treeSel = max(0, slices.Index(m.tree, was))
	m.refill()
}

// group is a category with its feeds in the order they're shown.
type group struct {
	cat   *library.Category
	feeds []*library.Feed
}

// sorted returns the categories in the order the user chose: by name, or by
// their newest article.
func (m *Model) sorted() []group {
	var out []group
	for _, c := range m.lib.Categories {
		out = append(out, group{c, c.Feeds})
	}
	if !m.lib.Appearance.NewestFirst {
		return out
	}
	now := time.Now()
	newest := func(f *library.Feed) time.Time {
		for _, e := range f.Entries {
			if !e.Date.After(now) { // some feeds date articles in the future
				return e.Date.Time
			}
		}
		return time.Time{}
	}
	byNewest := func(a, b *library.Feed) int { return newest(b).Compare(newest(a)) }
	for i, g := range out {
		// A copy: the library's own order is by name.
		out[i].feeds = slices.SortedStableFunc(slices.Values(g.feeds), byNewest)
	}
	slices.SortStableFunc(out, func(a, b group) int {
		if len(a.feeds) == 0 || len(b.feeds) == 0 {
			return len(b.feeds) - len(a.feeds)
		}
		return byNewest(a.feeds[0], b.feeds[0])
	})
	return out
}

func (m *Model) toggleSort() tea.Cmd {
	a := &m.lib.Appearance
	a.NewestFirst = !a.NewestFirst
	m.rebuild()
	if err := m.lib.SaveAppearance(); err != nil {
		return m.fail(err)
	}
	if a.NewestFirst {
		return m.say("Feeds with the newest articles come first")
	}
	return m.say("Feeds are sorted by name")
}

// refill fills the list with the selected node's articles.
func (m *Model) refill() {
	var was *library.Entry
	n := m.tree[m.treeSel]
	if n != m.lastSelected {
		m.sel, m.top, m.lastSelected = 0, 0, n
	} else if m.sel < len(m.entries) && m.sel > 0 {
		was = m.entries[m.sel]
	}
	var all []*library.Entry
	switch n.kind {
	case nodeAll:
		all = m.lib.Entries()
	case nodeLater:
		all = m.lib.Later()
	case nodeCategory:
		for _, f := range n.cat.Feeds {
			all = append(all, f.Entries...)
		}
		library.SortEntries(all)
	case nodeFeed:
		all = n.feed.Entries
	}
	terms := strings.Fields(strings.ToLower(m.query.Value()))
	m.entries = nil
	for _, e := range all {
		if (!m.unreadOnly || !e.Seen) && m.matches(e, terms) {
			m.entries = append(m.entries, e)
		}
	}
	if i := slices.Index(m.entries, was); was != nil && i >= 0 {
		m.sel = i
	}
	m.sel = max(0, min(m.sel, len(m.entries)-1))
}

func (m *Model) matches(e *library.Entry, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	if m.searchText == nil {
		m.searchText = map[*library.Entry]string{}
	}
	text, ok := m.searchText[e]
	if !ok {
		text = strings.ToLower(e.Title + "\n" + e.Author + "\n" + e.Feed.Title + "\n" + e.Body)
		m.searchText[e] = text
	}
	for _, t := range terms {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return true
}

func (m *Model) selectNode(i, dir int) {
	i = max(0, min(i, len(m.tree)-1))
	if m.tree[i].kind == nodeGap {
		i += dir
	}
	m.treeSel = i
	m.refill()
}

func (m *Model) selected() *library.Entry {
	if m.sel < len(m.entries) {
		return m.entries[m.sel]
	}
	return nil
}

func (m *Model) textInput() *textinput.Model {
	switch d := m.dialog.(type) {
	case *addDialog:
		return &d.inputs[d.focus]
	case *renameDialog:
		return &d.input
	}
	if m.dialog == nil && m.reader == nil && m.searching {
		return &m.query
	}
	return nil
}

func (m *Model) inputChanged() {
	if m.dialog == nil && m.searching {
		m.sel, m.top = 0, 0
		m.entries = nil
		m.refill()
	}
}

func (m *Model) browserKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if m.searching {
		switch k {
		case "esc":
			m.searching = false
			m.query.Reset()
			m.refill()
		case "enter", "down":
			m.searching, m.inList = false, true
		default:
			before := m.query.Value()
			next, cmd := m.query.Update(msg)
			m.query = next
			if next.Value() != before {
				m.inputChanged()
			}
			return cmd
		}
		return nil
	}

	switch k {
	case "?":
		m.dialog = m.newHelp()
	case "t":
		m.dialog = newThemeDialog(m)
	case "a":
		m.dialog = newAddDialog(m)
	case "e":
		f := m.tree[m.treeSel].feed
		if f == nil {
			return m.say("Select a feed to rename it")
		}
		m.dialog = newRenameDialog(f)
	case "/":
		m.searching = true
		m.query.CursorEnd()
	case "v":
		m.unreadOnly = !m.unreadOnly
		m.refill()
	case "s":
		return m.toggleSort()
	case "U":
		if m.update != nil {
			return m.say("Already updating")
		}
		return m.startUpdate(true)
	case "R":
		return m.markAllRead()
	case "u":
		return m.undoLast()
	case "<", ">":
		d := 1
		if k == "<" {
			d = -1
		}
		m.lib.Appearance.TreeWidth = max(15, min(m.lib.Appearance.TreeWidth+d, 100))
		return m.fail(m.lib.SaveAppearance())
	case "n", "p":
		// The next or previous feed, wherever the focus is.
		d := 1
		if k == "p" {
			d = -1
		}
		m.selectNode(m.treeSel+d, d)
	case "q":
		return tea.Quit
	default:
		if m.inList {
			return m.listKey(k)
		}
		m.treeKey(k)
	}
	return nil
}

func (m *Model) treeKey(k string) {
	switch k {
	case "j", "down":
		m.selectNode(m.treeSel+1, 1)
	case "k", "up":
		m.selectNode(m.treeSel-1, -1)
	case "g", "home":
		m.selectNode(0, 1)
	case "G", "end":
		m.selectNode(len(m.tree)-1, -1)
	case "l", "right", "enter", "tab":
		m.inList = len(m.entries) > 0
	case "esc":
		m.clearFilter()
	}
}

func (m *Model) clearFilter() bool {
	if m.query.Value() == "" && !m.unreadOnly {
		return false
	}
	m.query.Reset()
	m.unreadOnly = false
	m.refill()
	return true
}

func (m *Model) listKey(k string) tea.Cmd {
	e := m.selected()
	page := m.listHeight()
	switch k {
	case "j", "down":
		m.sel++
	case "k", "up":
		m.sel--
	case "ctrl+d":
		m.sel += page / 2
	case "ctrl+u":
		m.sel -= page / 2
	case "ctrl+f", "pgdown", "space":
		m.sel += page
	case "ctrl+b", "pgup":
		m.sel -= page
	case "g", "home":
		m.sel = 0
	case "G", "end":
		m.sel = len(m.entries) - 1
	case "h", "left", "tab":
		m.inList = false
	case "esc":
		if !m.clearFilter() {
			m.inList = false
		}
	case "enter", "l", "right":
		if e != nil {
			return m.openReader(m.entries, m.sel)
		}
	case "r":
		if e != nil {
			return m.fail(m.lib.SetSeen(e, !e.Seen))
		}
	case "L":
		if e != nil {
			return m.toggleLater(e)
		}
	case "o":
		if e != nil {
			return tea.Batch(m.fail(m.lib.SetSeen(e, true)), m.open(e.URL))
		}
	case "y":
		if e != nil {
			return m.copy(e.URL)
		}
	}
	m.sel = max(0, min(m.sel, len(m.entries)-1))
	return nil
}

func (m *Model) toggleLater(e *library.Entry) tea.Cmd {
	if err := m.lib.SetLater(e, !e.Later); err != nil {
		return m.fail(err)
	}
	text := "Added to Read Later"
	if !e.Later {
		text = "Removed from Read Later"
	}
	if m.reader == nil && m.tree[m.treeSel].kind == nodeLater {
		m.refill()
	}
	return m.say(text)
}

// markAllRead marks the listed articles read.
func (m *Model) markAllRead() tea.Cmd {
	step := undoStep{what: "Marked all read"}
	var err error
	for _, e := range m.entries {
		if e.Seen {
			continue
		}
		if err = m.lib.SetSeen(e, true); err != nil {
			break
		}
		step.entries = append(step.entries, e)
	}
	if len(step.entries) > 0 {
		m.undo = append(m.undo, step)
	}
	m.refill()
	if err != nil {
		return m.fail(err)
	}
	if len(step.entries) == 0 {
		return m.say("Nothing unread here")
	}
	return m.say("Marked " + count(len(step.entries), "article") + " read. Press u to undo.")
}

func (m *Model) undoLast() tea.Cmd {
	if len(m.undo) == 0 {
		return m.say("Nothing to undo")
	}
	step := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	for _, e := range step.entries {
		if err := m.lib.SetSeen(e, false); err != nil {
			return m.fail(err)
		}
	}
	m.refill()
	return m.say("Marked " + count(len(step.entries), "article") + " unread again")
}

// headRow returns the row of the headings. The feeds and articles start three
// rows below.
func (m *Model) headRow() int {
	if m.roomy() {
		return 1
	}
	return 0
}

func (m *Model) bodyRect() image.Rectangle {
	r := image.Rect(0, m.headRow()+3, m.w, m.h-1)
	if m.roomy() {
		r.Max.Y--
	}
	return r
}

// treeMargin is the empty space on each side of the tree.
func (m *Model) treeMargin() int {
	if m.w >= 110 {
		return 2
	}
	return 0
}

func (m *Model) treeWidth() int {
	return max(12, min(m.lib.Appearance.TreeWidth, m.w/2)) + 2*m.treeMargin()
}

// itemRows is how many rows an article takes in the list, with the empty one
// after it.
func (m *Model) itemRows() int {
	if m.roomy() {
		return 4
	}
	return 3
}

// listHeight is how many articles fit in the list.
func (m *Model) listHeight() int { return max(1, (m.bodyRect().Dy()+1)/m.itemRows()) }

// listColumn returns where the articles are. Long lines are hard to read, so
// it doesn't fill a wide window.
func (m *Model) listColumn() (x, w int) {
	tw := m.treeWidth()
	pane := m.w - tw
	margin := 1
	if pane >= 80 {
		margin = 3
	}
	w = min(pane-2*margin, 120)
	return tw + (pane-w)/2, w
}

// treeNodeAt returns the number of the tree's node at a point, or -1.
func (m *Model) treeNodeAt(at image.Point) int {
	body := m.bodyRect()
	i := m.treeTop + at.Y - body.Min.Y
	if !at.In(body) || at.X >= m.treeWidth() || i >= len(m.tree) || m.tree[i].kind == nodeGap {
		return -1
	}
	return i
}

func (m *Model) browserMouse(at image.Point, wheel int) tea.Cmd {
	body := m.bodyRect()
	if at.X < m.treeWidth() {
		if wheel != 0 {
			m.selectNode(m.treeSel+wheel, wheel)
			return nil
		}
		if at.Y == m.headRow() {
			return m.toggleSort()
		}
		m.inList = false
		if i := m.treeNodeAt(at); i >= 0 {
			m.selectNode(i, 1)
		}
		return nil
	}
	if wheel != 0 {
		m.sel = max(0, min(m.sel+wheel, len(m.entries)-1))
		return nil
	}
	i := m.top + (at.Y-body.Min.Y)/m.itemRows()
	if !at.In(body) || i >= len(m.entries) || i >= m.top+m.listHeight() {
		return nil
	}
	if m.inList && i == m.sel {
		return m.openReader(m.entries, i)
	}
	m.sel, m.inList = i, true
	return nil
}

func when(t time.Time) string {
	if t.Year() < 1971 {
		return "no date"
	}
	t = t.Local()
	now := time.Now()
	switch {
	case t.After(now.Add(-time.Hour)) && t.Before(now):
		return "just now"
	case t.YearDay() == now.YearDay() && t.Year() == now.Year():
		return "today " + t.Format("15:04")
	case t.Year() == now.Year():
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}

func (m *Model) drawBrowser(c *canvas) {
	s := newSkin(m.theme)
	c.fill(image.Rect(0, 0, m.w, m.h), s.page)
	m.drawTree(c, s)
	m.drawListHead(c, s)
	m.drawList(c, s)
}

func (m *Model) drawTree(c *canvas, s skin) {
	w, margin, body := m.treeWidth(), m.treeMargin(), m.bodyRect()
	c.fill(image.Rect(0, 0, w, m.h), s.panel)

	order := "A–Z"
	if m.lib.Appearance.NewestFirst {
		order = "newest"
	}
	ow := render.Width(order)
	c.put(margin+1, m.headRow(), w-margin-1, line{{Text: "\uf0f4  gazetea", Style: style{FG: s.accent, Bold: true}}}, nil, s.panel)
	if w-2*margin >= 22 {
		c.put(w-margin-ow-2, m.headRow(), ow+2, line{{Text: order}}, s.faint, s.panel)
	}

	rows := body.Dy()
	m.treeTop = scrollTo(m.treeTop, m.treeSel, rows, len(m.tree))
	for y := range rows {
		i := m.treeTop + y
		if i >= len(m.tree) {
			break
		}
		if m.tree[i].kind == nodeGap {
			continue
		}
		l, unread := m.nodeLine(s, m.tree[i])
		bg := s.panel
		bar := span{Text: " "}
		if i == m.treeSel {
			focused := !m.inList && !m.searching
			bg = s.selected(bg, focused)
			if focused {
				bar = span{Text: "▎", Style: style{FG: s.accent}}
			}
		}
		n := ""
		if unread > 0 && !m.cfg.HideUnreadCount {
			n = " " + itoa(unread) + " "
		}
		room := w - 2*margin - 1 - len(n)
		c.put(margin, body.Min.Y+y, room, append(line{bar}, l...), s.dim, bg)
		c.put(margin+room, body.Min.Y+y, len(n)+1, line{{Text: n}}, s.unread, bg)
	}
	c.scrollbar(w-1, body.Min.Y, rows, m.treeTop, len(m.tree), s.edge, s.panel)
}

// drawListHead draws the name of what's listed, with a line about it.
func (m *Model) drawListHead(c *canvas, s skin) {
	x, w := m.listColumn()
	y := m.headRow()
	n := m.tree[m.treeSel]
	name, icon := m.nodeName(n)
	head := line{{Text: "  " + icon + "  ", Style: style{FG: s.accent}}, {Text: name, Style: style{FG: s.strong, Bold: true}}}
	if m.searching {
		head = append(line{{Text: "  \uf002  ", Style: style{FG: s.accent}}, {Text: "Search: ", Style: style{FG: s.accent, Bold: true}}},
			inputLine(&m.query, max(1, w-16), style{FG: s.page, BG: s.accent}, true)...)
	}

	unread := 0
	for _, e := range m.entries {
		if !e.Seen {
			unread++
		}
	}
	right := line{{Text: count(len(m.entries), "article") + "  "}}
	if unread > 0 && !m.cfg.HideUnreadCount {
		right = append(line{{Text: itoa(unread) + " unread", Style: style{FG: s.unread}}, {Text: " · "}}, right...)
	}
	rw := right.Width()
	if rw > w/2 {
		rw = 0
	}
	c.put(x, y, w-rw, head, s.text, s.page)
	c.put(x+w-rw, y, rw, right, s.faint, s.page)

	about := line{{Text: "     "}}
	add := func(text string, st style) {
		if len(about) > 1 {
			about = append(about, span{Text: " · "})
		}
		about = append(about, span{Text: text, Style: st})
	}
	if m.unreadOnly {
		add("unread only", style{FG: s.unread})
	}
	if q := m.query.Value(); q != "" && !m.searching {
		add("“"+q+"”", style{FG: s.accent})
	}
	switch n.kind {
	case nodeFeed:
		if n.feed.LastError != "" {
			add("⚠ last update failed: "+n.feed.LastError, style{FG: s.warn})
		} else {
			add(n.feed.URL, style{})
		}
	case nodeCategory:
		add(count(len(n.cat.Feeds), "feed"), style{})
	case nodeAll:
		feeds := 0
		for range m.lib.Feeds() {
			feeds++
		}
		add(count(feeds, "feed"), style{})
	}
	c.put(x, y+1, w-2, about, s.faint, s.page)
}

func (m *Model) drawList(c *canvas, s skin) {
	body := m.bodyRect()
	x, w := m.listColumn()
	n, rows := m.listHeight(), m.itemRows()
	m.top = scrollTo(m.top, m.sel, n, len(m.entries))
	for i := range n {
		if m.top+i < len(m.entries) {
			m.drawItem(c, s, x, body.Min.Y+i*rows, w, m.entries[m.top+i], m.top+i == m.sel)
		}
	}
	if len(m.entries) == 0 {
		text := "No articles here."
		switch {
		case m.empty():
			text = "No feeds yet. Press a to add one."
		case m.query.Value() != "" || m.unreadOnly:
			text = "No articles match. Esc shows all."
		case m.tree[m.treeSel].kind == nodeLater:
			text = "Nothing saved. Press L on an article to read it later."
		}
		pad := max(2, (w-render.Width(text))/2)
		c.put(x, body.Min.Y+body.Dy()/3, w, line{{Text: strings.Repeat(" ", pad) + text}}, s.dim, s.page)
	}
	c.scrollbar(m.w-1, body.Min.Y, body.Dy(), m.top*rows, len(m.entries)*rows-1, s.edge, s.page)
}

func scrollTo(top, sel, height, total int) int {
	if sel < top {
		top = sel
	}
	if sel >= top+height {
		top = sel - height + 1
	}
	return max(0, min(top, total-height))
}

func (m *Model) nodeName(n node) (name, icon string) {
	switch n.kind {
	case nodeAll:
		return "All Articles", "\uf1ea"
	case nodeLater:
		return "Read Later", "\uf02d"
	case nodeCategory:
		return n.cat.Title(), "\uf07c"
	case nodeFeed:
		return n.feed.Title, "\uf09e"
	}
	return "", ""
}

func (m *Model) nodeLine(s skin, n node) (line, int) {
	name, icon := m.nodeName(n)
	unread := 0
	iconStyle, nameStyle := style{FG: s.faint}, style{}
	indent := " "
	switch n.kind {
	case nodeAll:
		for _, c := range m.lib.Categories {
			unread += c.Unread()
		}
		iconStyle.FG = s.accent
	case nodeLater:
		iconStyle.FG = s.accent
	case nodeCategory:
		unread = n.cat.Unread()
		iconStyle.FG, nameStyle.FG = s.accent, s.text
		nameStyle.Bold = true
	case nodeFeed:
		unread = n.feed.Unread
		indent = "   "
		if n.feed.LastError != "" {
			icon, iconStyle.FG = "⚠", s.warn
		}
	}
	if unread > 0 {
		nameStyle = style{FG: s.strong, Bold: true}
	}
	return line{{Text: indent}, {Text: icon + "  ", Style: iconStyle}, {Text: name, Style: nameStyle}}, unread
}

// drawItem draws an article of the list in its rows, apart from the empty one
// after it.
func (m *Model) drawItem(c *canvas, s skin, x, y, w int, e *library.Entry, selected bool) {
	rows := m.itemRows() - 1
	bg := s.page
	bar := span{Text: " "}
	if selected {
		bg = s.selected(bg, m.inList)
		if m.inList {
			bar = span{Text: "▎", Style: style{FG: s.accent}}
		}
		// Half a row more above and below.
		c.put(x, y-1, w, line{{Text: strings.Repeat("▄", w)}}, bg, s.page)
		if y+rows < m.bodyRect().Max.Y {
			c.put(x, y+rows, w, line{{Text: strings.Repeat("▀", w)}}, bg, s.page)
		}
	}
	mark, title := span{Text: "   "}, style{FG: s.dim}
	if !e.Seen {
		mark, title = span{Text: " ● ", Style: style{FG: s.unread}}, style{FG: s.strong, Bold: true}
	}
	right := line{{Text: "  " + when(e.Date.Time) + "  "}}
	if e.Later {
		right = append(line{{Text: "  \uf02e", Style: style{FG: s.accent}}}, right...)
	}
	rw := right.Width()
	if rw > w/2 {
		rw = 0
	}
	c.put(x, y, w-rw, line{bar, mark, {Text: " " + e.Title, Style: title}}, nil, bg)
	c.put(x+w-rw, y, rw, right, s.faint, bg)

	source := e.Feed.Title
	if m.tree[m.treeSel].kind == nodeFeed && e.Author != "" && !e.Feed.Is(e.Author) {
		source = e.Author
	}
	from := line{bar, {Text: "    "}, {Text: source, Style: style{FG: mix(s.accent, s.dim, 0.35)}}}
	if rows == 2 {
		if e.Description != "" {
			from = append(from, span{Text: "  " + e.Description})
		}
	} else {
		if e.Author != "" && e.Author != source && !e.Feed.Is(e.Author) {
			from = append(from, span{Text: " · " + e.Author})
		}
		c.put(x, y+2, w-2, line{bar, {Text: "    " + e.Description}}, s.dim, bg)
		c.put(x+w-2, y+2, 2, nil, nil, bg)
	}
	c.put(x, y+1, w-2, from, s.faint, bg)
	c.put(x+w-2, y+1, 2, nil, nil, bg)
}
