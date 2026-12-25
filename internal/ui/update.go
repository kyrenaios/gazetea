package ui

import (
	"fmt"
	"image"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kyrenaios/gazetea/internal/config"
	"github.com/kyrenaios/gazetea/internal/feed"
	"github.com/kyrenaios/gazetea/internal/library"
)

type updateRun struct {
	ch                     <-chan feed.Done
	total, done, new, fail int
	last                   string
}

type (
	updateMsg struct {
		d  feed.Done
		ok bool
	}
	picMsg struct {
		key string
		img image.Image
		err error
	}
	addedMsg struct {
		res      *feed.Result
		category string
		err      error
	}
	toastOverMsg int
	openedMsg    struct{ err error }
)

func (m *Model) startUpdate(force bool) tea.Cmd {
	if m.update != nil {
		return nil
	}
	var feeds []*library.Feed
	for f := range m.lib.Feeds() {
		feeds = append(feeds, f)
	}
	if len(feeds) == 0 {
		return nil
	}
	m.update = &updateRun{ch: feed.UpdateAll(m.ctx, feeds, m.cfg.Parallel, force), total: len(feeds)}
	return m.update.wait
}

func (u *updateRun) wait() tea.Msg {
	d, ok := <-u.ch
	return updateMsg{d, ok}
}

func (m *Model) onUpdate(msg updateMsg) tea.Cmd {
	u := m.update
	if !msg.ok {
		m.update = nil
		var parts []string
		if u.new > 0 {
			parts = append(parts, count(u.new, "new article"))
		}
		if u.fail > 0 {
			parts = append(parts, count(u.fail, "feed")+" could not be updated")
		}
		if len(parts) == 0 {
			return nil
		}
		return m.say(strings.Join(parts, ", "))
	}
	n, err := feed.Apply(m.lib, msg.d)
	u.done++
	u.new += n
	u.last = msg.d.Feed.Title
	if err != nil {
		u.fail++
	}
	if n > 0 {
		m.rebuild()
	}
	return u.wait
}

func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

// say shows a short message for a while.
func (m *Model) say(s string) tea.Cmd {
	m.toast = s
	m.toastID++
	id := m.toastID
	wait := 3*time.Second + time.Duration(len(s))*40*time.Millisecond
	return tea.Tick(wait, func(time.Time) tea.Msg { return toastOverMsg(id) })
}

func (m *Model) fail(err error) tea.Cmd {
	if err == nil {
		return nil
	}
	slog.Error("action failed", "err", err)
	return m.say("Error: " + feed.CleanLine(err.Error()))
}

// start runs every program the interface needs beside itself. The tests replace
// it, so that they never open a browser or touch the clipboard.
var start = config.StartDetached

func (m *Model) open(link string) tea.Cmd {
	cmd := m.cfg.Hooks.OpenCommand(link)
	if cmd == nil {
		return m.say("This link can't be opened: " + link)
	}
	if m.cfg.Hooks.OpenLink != "" && m.cfg.Hooks.OpenLinkTerminal {
		return tea.ExecProcess(cmd, func(err error) tea.Msg { return openedMsg{err} })
	}
	if err := start(cmd); err != nil {
		return m.fail(err)
	}
	return m.say("Opened " + link)
}

// copy puts text on the clipboard through the terminal, and through the
// desktop's own tool as well, since tmux or the terminal may not allow it.
func (m *Model) copy(text string) tea.Cmd {
	var tool *exec.Cmd
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tool = exec.Command("wl-copy")
	} else if os.Getenv("DISPLAY") != "" {
		tool = exec.Command("xclip", "-selection", "clipboard")
	}
	if tool != nil {
		tool.Stdin = strings.NewReader(text)
		if err := start(tool); err != nil {
			slog.Info("clipboard tool not started", "err", err) // the terminal may still do it
		}
	}
	return tea.Batch(tea.SetClipboard(text), m.say("Copied "+text))
}

func (m *Model) load(key, link string, side int) tea.Cmd {
	if m.pics[key] != nil {
		return nil
	}
	m.pics[key] = &picture{}
	return func() tea.Msg {
		img, err := m.loader.Load(m.ctx, link, side)
		return picMsg{key, img, err}
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.layoutReader()
	case tea.ImageSupportMsg:
		if m.cells != msg {
			m.cells = msg
			m.layoutReader()
		}
	case updateMsg:
		return m, m.onUpdate(msg)
	case picMsg:
		p := m.pics[msg.key]
		if p == nil {
			return m, nil // its article was closed
		}
		p.img, p.err, p.done = msg.img, msg.err, true
		if msg.err != nil {
			slog.Info("picture not loaded", "url", msg.key, "err", msg.err)
		}
		m.pictureLoaded(msg.key)
	case addedMsg:
		return m, m.onAdded(msg)
	case toastOverMsg:
		if int(msg) == m.toastID {
			m.toast = ""
		}
	case openedMsg:
		return m, m.fail(msg.err)
	case tea.ResumeMsg:
		m.epoch++
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "ctrl+z":
			return m, tea.Suspend
		case "ctrl+l":
			m.epoch++
			return m, tea.ClearScreen
		}
		switch {
		case m.dialog != nil:
			return m, m.dialog.key(m, msg)
		case m.viewer != nil:
			return m, m.viewerKey(msg)
		case m.reader != nil:
			return m, m.readerKey(msg)
		}
		return m, m.browserKey(msg)
	case tea.PasteMsg:
		if in := m.textInput(); in != nil {
			next, cmd := in.Update(msg)
			*in = next
			m.inputChanged()
			return m, cmd
		}
	case tea.MouseWheelMsg, tea.MouseClickMsg:
		return m, m.mouse(msg.(tea.MouseMsg))
	}
	return m, nil
}

func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	e := msg.Mouse()
	wheel := 0
	switch e.Button {
	case tea.MouseWheelDown:
		wheel = 1
	case tea.MouseWheelUp:
		wheel = -1
	case tea.MouseLeft:
	default:
		return nil
	}
	at := image.Pt(e.X, e.Y)
	switch {
	case m.dialog != nil:
		r := m.dialogRect()
		if wheel == 0 && !at.In(r) {
			return m.dialog.cancel(m)
		}
		return m.dialog.mouse(m, at.Sub(r.Min).Sub(image.Pt(dialogPadX, dialogPadY)), wheel)
	case m.viewer != nil:
		if wheel != 0 {
			return m.viewerStep(wheel)
		}
		m.closeViewer()
		return nil
	case wheel == 0 && e.Y == m.h-1:
		m.dialog = m.newHelp()
		return nil
	case m.reader != nil:
		return m.readerMouse(at, wheel)
	}
	return m.browserMouse(at, wheel)
}
