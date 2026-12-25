package pics

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"
)

// Detect says how to draw pictures, and warns when tmux is in the way.
//
// Bubble Tea finds out for most terminals, but uses Kitty graphics only in
// terminals it knows by name. st with the graphics patch isn't one of them,
// though it draws them the same way, so it's found here.
func Detect(setting string) (p tea.ImageProtocol, warning string) {
	switch setting {
	case "kitty":
		p = tea.ImageProtocolKitty
	case "sixel":
		return tea.ImageProtocolSixel, ""
	case "iterm2":
		return tea.ImageProtocolITerm2, ""
	case "halfblocks", "off":
		return tea.ImageProtocolHalfBlocks, ""
	}
	inTmux := os.Getenv("TMUX") != ""
	var name string
	if inTmux {
		name = tmux("display", "-p", "#{client_termtype}")
	} else if strings.HasPrefix(os.Getenv("TERM"), "st") {
		name = askName()
	}
	return choose(p, name, inTmux, func() bool { return tmux("show", "-Apv", "allow-passthrough") == "off" })
}

func choose(p tea.ImageProtocol, name string, inTmux bool, blocked func() bool) (tea.ImageProtocol, string) {
	name = strings.ToLower(name)
	st := strings.HasPrefix(name, "st-graphics")
	draws := st || p == tea.ImageProtocolKitty || strings.Contains(name, "kitty") || strings.Contains(name, "ghostty")
	if inTmux && draws && blocked() {
		return tea.ImageProtocolHalfBlocks, "Pictures are coarse because tmux blocks them. Add this to tmux.conf: set -g allow-passthrough on"
	}
	if st {
		p = tea.ImageProtocolKitty
	}
	return p, ""
}

func tmux(args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if pane := os.Getenv("TMUX_PANE"); pane != "" {
		args = append([]string{args[0], "-t", pane}, args[1:]...)
	}
	out, _ := exec.CommandContext(ctx, "tmux", args...).Output()
	return strings.TrimSpace(string(out))
}

// askName asks the terminal for its name. It must run before the UI starts.
func askName() string {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return ""
	}
	defer tty.Close()
	fd := int(tty.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return ""
	}
	defer func() { _ = term.Restore(fd, old) }()
	// Every terminal answers the second question, so there's no need to wait
	// long for one that doesn't know the first.
	//
	// st knows only this form of the question, not the one with a 0.
	if _, err := tty.WriteString("\x1b[>q\x1b[c"); err != nil {
		return ""
	}
	return parseName(readReply(fd, 300*time.Millisecond))
}

func parseName(reply string) string {
	_, rest, ok := strings.Cut(reply, "\x1bP>|")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "\x1b")
	return name
}
