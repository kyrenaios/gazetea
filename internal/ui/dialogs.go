package ui

import (
	"image"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/kyrenaios/gazetea/internal/feed"
	"github.com/kyrenaios/gazetea/internal/importer"
	"github.com/kyrenaios/gazetea/internal/library"
	"github.com/kyrenaios/gazetea/internal/render"
	"github.com/kyrenaios/gazetea/internal/theme"
)

// dialog is a box in front of the screen.
type dialog interface {
	title() string
	// size is what the content would like; it gets less on a small screen.
	size(m *Model) (w, h int)
	draw(m *Model, w, h int) []line
	key(m *Model, msg tea.KeyPressMsg) tea.Cmd
	// mouse gets a click at a point of the content, or a turn of the wheel.
	mouse(m *Model, at image.Point, wheel int) tea.Cmd
	cancel(m *Model) tea.Cmd
}

const dialogPadX, dialogPadY = 4, 2

func (m *Model) dialogRect() image.Rectangle {
	w, h := m.dialog.size(m)
	w, h = min(w+2*dialogPadX, m.w), min(h+2*dialogPadY, m.h)
	return image.Rect(0, 0, w, h).Add(image.Pt((m.w-w)/2, (m.h-h)/2))
}

func (m *Model) drawDialog(c *canvas) {
	s := newSkin(m.theme)
	if _, ok := m.dialog.(*themeDialog); !ok { // that one shows the theme on the screen behind it
		c.dim(s.page)
	}
	r := m.dialogRect()
	bg := s.panel
	edge := style{FG: s.edge}
	inner := r.Dx() - 2
	title := " " + m.dialog.title() + " "
	c.put(r.Min.X, r.Min.Y, r.Dx(), line{
		{Text: "╭──", Style: edge}, {Text: title, Style: style{FG: s.accent, Bold: true}},
		{Text: strings.Repeat("─", max(0, inner-2-render.Width(title))) + "╮", Style: edge},
	}, s.text, bg)
	for y := r.Min.Y + 1; y < r.Max.Y-1; y++ {
		c.put(r.Min.X, y, r.Dx(), line{{Text: "│", Style: edge}, {Text: strings.Repeat(" ", max(0, inner))}, {Text: "│", Style: edge}}, s.text, bg)
	}
	c.put(r.Min.X, r.Max.Y-1, r.Dx(), line{{Text: "╰" + strings.Repeat("─", max(0, inner)) + "╯", Style: edge}}, s.text, bg)
	w, h := r.Dx()-2*dialogPadX, r.Dy()-2*dialogPadY
	links := len(c.urls)
	if _, ok := m.dialog.(*help); ok {
		c.urls = append(c.urls[:links:links], aboutLinks...)
	}
	for i, l := range m.dialog.draw(m, w, h) {
		if i >= h {
			break
		}
		for j := range l {
			if l[j].Link > 0 {
				l[j].Link += links
			}
		}
		c.put(r.Min.X+dialogPadX, r.Min.Y+dialogPadY+i, w, l, s.text, bg)
	}
	if d, ok := m.dialog.(*help); ok {
		c.scrollbar(r.Max.X-2, r.Min.Y+dialogPadY+helpHead, h-helpHead, d.top, len(d.lines(m, w)), s.edge, bg)
	}
	c.boxes = append(c.boxes, r)
}

func (m *Model) closeDialog() tea.Cmd {
	m.dialog = nil
	return nil
}

// help has a tab with the keys of the current screen and one about gazetea.
type help struct {
	rows [][2]string // key and what it does; only a key is a heading
	tab  int
	top  int
}

var helpTabs = []string{"Keys", "About"}

// helpHead is how many rows the tabs take.
const helpHead = 3

var browserHelp = [][2]string{
	{"Moving", ""},
	{"j/k ↓/↑", "down, up"},
	{"g/G", "first, last"},
	{"Ctrl+d/u, Ctrl+f/b", "half a page, a page"},
	{"l/Enter, h/Esc", "to the articles and back"},
	{"n/p", "next, previous feed"},
	{"Articles", ""},
	{"Enter", "read"},
	{"o", "open in the browser"},
	{"y", "copy the link"},
	{"r", "read or unread"},
	{"R", "mark all listed read"},
	{"u", "undo marking all read"},
	{"L", "read later"},
	{"/", "search, Esc clears"},
	{"v", "unread only"},
	{"App", ""},
	{"a", "add a feed"},
	{"e", "rename the selected feed"},
	{"U", "fetch new articles"},
	{"s", "sort feeds by name or newest article"},
	{"t", "theme"},
	{"</>", "width of the feed tree"},
	{"Ctrl+l", "draw the screen again"},
	{"Ctrl+z", "suspend"},
	{"q", "quit"},
}

var readerHelp = [][2]string{
	{"Moving", ""},
	{"j/k ↓/↑", "scroll"},
	{"Ctrl+d/u, Ctrl+f/b", "half a page, a page"},
	{"Space", "a page, then the next article"},
	{"gg/G", "start, end"},
	{"n/p", "next, previous article"},
	{"Article", ""},
	{"f", "follow a link by its number"},
	{"i", "picture on the full screen"},
	{"o", "open in the browser"},
	{"y", "copy the link"},
	{"L", "read later"},
	{"r", "read or unread"},
	{"App", ""},
	{"</>", "width of the text"},
	{"t", "theme"},
	{"Ctrl+l", "draw the screen again"},
	{"Ctrl+z", "suspend"},
	{"Esc/q", "back"},
}

func (m *Model) newHelp() dialog {
	if m.reader != nil {
		return &help{rows: readerHelp}
	}
	return &help{rows: browserHelp}
}

func (d *help) title() string { return "Help" }
func (d *help) size(*Model) (int, int) {
	return 62, len(d.rows) + 2 + helpHead // an empty line before two of the headings
}

func (d *help) lines(m *Model, w int) []line {
	s := newSkin(m.theme)
	if d.tab == 1 {
		return aboutLines(s, w)
	}
	var out []line
	for i, r := range d.rows {
		if r[1] == "" {
			if i > 0 {
				out = append(out, nil)
			}
			out = append(out, line{{Text: r[0], Style: style{FG: s.accent, Bold: true}}})
			continue
		}
		out = append(out, line{{Text: "  " + r[0] + strings.Repeat(" ", max(1, 22-render.Width(r[0]))), Style: style{FG: s.strong, Bold: true}}, {Text: r[1], Style: style{FG: s.dim}}})
	}
	return out
}

func (d *help) draw(m *Model, w, h int) []line {
	s := newSkin(m.theme)
	var tabs, under line
	for i, t := range helpTabs {
		st, rule := style{FG: s.faint}, style{FG: s.edge}
		mark := "─"
		if i == d.tab {
			st, rule = style{FG: s.accent, Bold: true}, style{FG: s.accent}
			mark = "━"
		}
		t = "  " + t + "  "
		tabs = append(tabs, span{Text: t, Style: st})
		under = append(under, span{Text: strings.Repeat(mark, render.Width(t)), Style: rule})
	}
	note := "Tab: switch"
	if pad := w - tabs.Width() - len(note); pad > 0 {
		tabs = append(tabs, span{Text: strings.Repeat(" ", pad) + note, Style: style{FG: s.faint}})
	}
	under = append(under, span{Text: strings.Repeat("─", max(0, w-under.Width())), Style: style{FG: s.edge}})
	body := d.lines(m, w)
	d.top = max(0, min(d.top, len(body)-(h-helpHead)))
	return append([]line{tabs, under, nil}, body[d.top:]...)
}

func (d *help) show(tab int) { d.tab, d.top = (tab+len(helpTabs))%len(helpTabs), 0 }

func (d *help) key(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	page := max(1, m.dialogRect().Dy()-2*dialogPadY-helpHead-1)
	switch msg.String() {
	case "j", "down":
		d.top++
	case "k", "up":
		d.top--
	case "space", "pgdown", "ctrl+f", "ctrl+d":
		d.top += page
	case "pgup", "ctrl+b", "ctrl+u":
		d.top -= page
	case "g", "home":
		d.top = 0
	case "G", "end":
		d.top = 1 << 20 // draw limits it
	case "tab", "l", "right":
		d.show(d.tab + 1)
	case "shift+tab", "h", "left":
		d.show(d.tab - 1)
	case "esc", "q", "?", "enter":
		return m.closeDialog()
	}
	return nil
}

func (d *help) mouse(m *Model, at image.Point, wheel int) tea.Cmd {
	if wheel != 0 {
		d.top += wheel
		return nil
	}
	w := m.dialogRect().Dx() - 2*dialogPadX
	if at.Y == 0 || at.Y == 1 {
		x := 0
		for i, t := range helpTabs {
			x += render.Width(t) + 4
			if at.X >= 0 && at.X < x {
				d.show(i)
				break
			}
		}
		return nil
	}
	ls := d.lines(m, w)
	if i := at.Y - helpHead + d.top; at.Y >= helpHead && i < len(ls) {
		for _, s := range ls[i].Cut(at.X, at.X+1) {
			if s.Link > 0 {
				return m.open(aboutLinks[s.Link-1])
			}
		}
	}
	return nil
}
func (d *help) cancel(m *Model) tea.Cmd { return m.closeDialog() }

// themeDialog picks a theme and shows it right away.
type themeDialog struct {
	sel, top int
	was      *theme.Theme
}

func newThemeDialog(m *Model) *themeDialog {
	d := &themeDialog{was: m.theme}
	for i, t := range m.themes {
		if t == m.theme {
			d.sel = i
		}
	}
	return d
}

func (d *themeDialog) title() string            { return "Theme" }
func (d *themeDialog) size(m *Model) (int, int) { return 40, min(len(m.themes), max(5, m.h-10)) }

func (d *themeDialog) draw(m *Model, w, h int) []line {
	th := m.theme.Base
	d.top = scrollTo(d.top, d.sel, h, len(m.themes))
	var out []line
	for i := d.top; i < min(len(m.themes), d.top+h); i++ {
		t := m.themes[i]
		l := line{{Text: " " + t.Name}}
		if i == d.sel {
			l = line{{Text: " " + t.Name + strings.Repeat(" ", max(0, w-9-render.Width(t.Name))), Style: style{FG: th[0], BG: th[8]}}}
		} else if pad := w - 8 - l.Width(); pad > 0 {
			l = append(l, span{Text: strings.Repeat(" ", pad)})
		}
		for _, c := range []int{0, 5, 8, 9, 11, 13} {
			l = append(l, span{Text: "█", Style: style{FG: t.Base[c]}})
		}
		out = append(out, l)
	}
	return out
}

func (d *themeDialog) pick(m *Model, i int) {
	d.sel = max(0, min(i, len(m.themes)-1))
	m.theme = m.themes[d.sel]
	m.layoutReader()
}

func (d *themeDialog) save(m *Model) tea.Cmd {
	m.dialog = nil
	m.lib.Appearance.Theme = m.theme.Name
	return m.fail(m.lib.SaveAppearance())
}

func (d *themeDialog) key(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "j", "down":
		d.pick(m, d.sel+1)
	case "k", "up":
		d.pick(m, d.sel-1)
	case "g", "home":
		d.pick(m, 0)
	case "G", "end":
		d.pick(m, len(m.themes)-1)
	case "enter", "space":
		return d.save(m)
	case "esc", "q", "t":
		return d.cancel(m)
	}
	return nil
}

func (d *themeDialog) mouse(m *Model, at image.Point, wheel int) tea.Cmd {
	if wheel != 0 {
		d.pick(m, d.sel+wheel)
		return nil
	}
	_, h := d.size(m)
	if i := d.top + at.Y; at.Y >= 0 && at.Y < h && i < len(m.themes) {
		if i == d.sel {
			return d.save(m)
		}
		d.pick(m, i)
	}
	return nil
}

func (d *themeDialog) cancel(m *Model) tea.Cmd {
	m.theme = d.was
	m.layoutReader()
	return m.closeDialog()
}

// addDialog subscribes to a feed.
type addDialog struct {
	inputs [2]textinput.Model // address and category
	focus  int
	busy   bool
	err    string
}

func newAddDialog(m *Model) *addDialog {
	d := &addDialog{inputs: [2]textinput.Model{newInput(), newInput()}}
	category := library.DefaultCategory
	if n := m.tree[m.treeSel]; n.cat != nil {
		category = n.cat.Title()
	}
	d.inputs[1].SetValue(category)
	return d
}

func (d *addDialog) title() string          { return "Add a feed" }
func (d *addDialog) size(*Model) (int, int) { return 64, 9 }

// inputField draws a text input under its name.
func (s skin) inputField(input *textinput.Model, name string, w int, focused bool) []line {
	label := style{FG: s.dim}
	if focused {
		label = style{FG: s.accent, Bold: true}
	}
	bg := s.selected(s.panel, false)
	in := inputLine(input, w-2, style{FG: s.page, BG: s.accent}, focused)
	for i := range in {
		if in[i].BG == nil {
			in[i].BG = bg
		}
	}
	if pad := w - in.Width(); pad > 0 {
		in = append(in, span{Text: strings.Repeat(" ", pad), Style: style{BG: bg}})
	}
	return []line{{{Text: name, Style: label}}, in}
}

func (d *addDialog) draw(m *Model, w, _ int) []line {
	s := newSkin(m.theme)
	field := func(i int, name string) []line { return s.inputField(&d.inputs[i], name, w, d.focus == i) }
	out := field(0, "Address of the feed or its website")
	out = append(out, nil)
	out = append(out, field(1, "Category")...)
	out = append(out, nil)
	switch {
	case d.busy:
		return append(out, line{{Text: "Fetching…"}})
	case d.err != "":
		return append(out, render.Wrap(line{{Text: d.err, Style: style{FG: s.warn}}}, w)...)
	}
	return append(out, s.hintLine([]string{"↵", "add", "Tab", "next field", "Esc", "cancel"}, w))
}

func (d *addDialog) key(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		return d.cancel(m)
	case "tab", "shift+tab", "down", "up":
		d.focus = 1 - d.focus
	case "enter":
		if d.busy {
			return nil
		}
		link := strings.TrimSpace(d.inputs[0].Value())
		if link != "" && !strings.Contains(link, "://") {
			link = "https://" + link
		}
		if err := feed.CheckURL(link); err != nil {
			d.err = err.Error()
			return nil
		}
		d.busy, d.err = true, ""
		category := d.inputs[1].Value()
		return func() tea.Msg {
			res, err := feed.Discover(m.ctx, link)
			return addedMsg{res, category, err}
		}
	default:
		if d.busy {
			return nil
		}
		next, cmd := d.inputs[d.focus].Update(msg)
		d.inputs[d.focus] = next
		return cmd
	}
	return nil
}

func (d *addDialog) mouse(_ *Model, at image.Point, wheel int) tea.Cmd {
	if wheel == 0 && at.Y >= 0 {
		d.focus = min(at.Y/3, 1)
	}
	return nil
}
func (d *addDialog) cancel(m *Model) tea.Cmd { return m.closeDialog() }

func (m *Model) onAdded(msg addedMsg) tea.Cmd {
	d, _ := m.dialog.(*addDialog)
	if d == nil || !d.busy {
		return nil // cancelled
	}
	d.busy = false
	err := msg.err
	if err == nil {
		err = m.lib.AddFeed(msg.res.Feed, msg.category)
	}
	if err != nil {
		d.err = err.Error()
		return nil
	}
	n, err := feed.Apply(m.lib, feed.Done{Feed: msg.res.Feed, Result: msg.res})
	m.dialog = nil
	m.rebuild()
	for i, n := range m.tree {
		if n.feed == msg.res.Feed {
			m.selectNode(i, 1)
		}
	}
	if err != nil {
		return m.fail(err)
	}
	return m.say("Added " + msg.res.Feed.Title + " with " + count(n, "article"))
}

// renameDialog changes the title of a feed.
type renameDialog struct {
	feed  *library.Feed
	input textinput.Model
}

func newRenameDialog(f *library.Feed) *renameDialog {
	d := &renameDialog{f, newInput()}
	d.input.SetValue(f.Title)
	d.input.CursorEnd()
	return d
}

func (d *renameDialog) title() string { return "Rename feed" }
func (d *renameDialog) size(*Model) (int, int) {
	if d.feed.OriginalTitle != "" {
		return 64, 6
	}
	return 64, 4
}

func (d *renameDialog) draw(m *Model, w, _ int) []line {
	s := newSkin(m.theme)
	out := append(s.inputField(&d.input, "Name", w, true), nil)
	if o := d.feed.OriginalTitle; o != "" {
		out = append(out, line{{Text: "Empty for the original: " + o, Style: style{FG: s.dim}}}, nil)
	}
	return append(out, s.hintLine([]string{"↵", "rename", "Ctrl+u", "clear", "Esc", "cancel"}, w))
}

func (d *renameDialog) key(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		return d.cancel(m)
	case "enter":
		m.dialog = nil
		was := d.feed.Title
		if err := m.lib.RenameFeed(d.feed, feed.Truncate(feed.CleanLine(d.input.Value()), 256)); err != nil {
			return m.fail(err)
		}
		if d.feed.Title == was {
			return nil
		}
		m.searchText = nil // it holds the title
		m.rebuild()
		return m.say("Renamed to " + d.feed.Title)
	}
	next, cmd := d.input.Update(msg)
	d.input = next
	return cmd
}

func (d *renameDialog) mouse(*Model, image.Point, int) tea.Cmd { return nil }
func (d *renameDialog) cancel(m *Model) tea.Cmd                { return m.closeDialog() }

// welcome greets a new user and offers to import from bulletty.
type welcome struct{ bulletty string }

func newWelcome(bulletty string) *welcome { return &welcome{bulletty} }

func (d *welcome) title() string            { return "Welcome to gazetea" }
func (d *welcome) size(m *Model) (int, int) { return 60, len(d.draw(m, min(60, m.w-2*dialogPadX), 0)) }

func (d *welcome) draw(m *Model, w, _ int) []line {
	th := m.theme.Base
	key := func(k, what string) line {
		return line{{Text: k + strings.Repeat(" ", max(1, 8-len(k))), Style: style{FG: th[9], Bold: true}}, {Text: what}}
	}
	if d.bulletty == "" {
		return []line{
			{{Text: "There are no feeds yet."}}, nil,
			key("a", "add a feed"), key("Esc", "look around"), nil,
			{{Text: "To import a list: gazetea import FILE.opml", Style: style{FG: th[4]}}},
		}
	}
	out := render.Wrap(line{{Text: "There's a bulletty library in " + d.bulletty + ". Import it? bulletty's own files stay as they are."}}, w)
	return append(out, nil,
		key("Enter", "import feeds, articles and settings"),
		key("f", "import only the feeds"),
		key("Esc", "start empty"))
}

func (d *welcome) key(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch {
	case k == "esc", k == "q":
		return d.cancel(m)
	case k == "a" && d.bulletty == "":
		m.dialog = newAddDialog(m)
	case d.bulletty != "" && (k == "enter" || k == "f"):
		return d.run(m, k == "f")
	}
	return nil
}

func (d *welcome) run(m *Model, feedsOnly bool) tea.Cmd {
	m.dialog = nil
	s, err := importer.Bulletty(m.lib, d.bulletty, feedsOnly)
	m.theme = theme.Find(m.themes, m.lib.Appearance.Theme)
	m.rebuild()
	if err != nil {
		return m.fail(err)
	}
	return tea.Batch(m.say(s.String()), m.startUpdate(false))
}

func (d *welcome) mouse(*Model, image.Point, int) tea.Cmd { return nil }
func (d *welcome) cancel(m *Model) tea.Cmd                { return m.closeDialog() }
