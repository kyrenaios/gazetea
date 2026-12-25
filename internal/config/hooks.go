package config

import (
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"syscall"
)

// RunShell runs a before_tui or after_tui hook and waits for it.
func RunShell(name, command string) {
	if command == "" {
		return
	}
	cmd := exec.Command("sh", "-c", command)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		slog.Error("hook failed", "hook", name, "err", err)
	}
}

var placeholder = regexp.MustCompile(`"%s"|'%s'|%s`)

// OpenCommand returns the command that opens a link, or nil if the link isn't
// one to hand to a browser. Links come from feeds, so the link is passed as an
// argument and never becomes part of the shell command.
func (h Hooks) OpenCommand(link string) *exec.Cmd {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return nil
	}
	if h.OpenLink == "" {
		return exec.Command("xdg-open", link)
	}
	return exec.Command("sh", "-c", placeholder.ReplaceAllLiteralString(h.OpenLink, `"$1"`), "sh", link)
}

// StartDetached starts a command in its own session, so it neither blocks the
// app nor dies with it.
func StartDetached(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			slog.Error("program failed", "cmd", cmd.Args[0], "err", err)
		}
	}()
	return nil
}
