package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoadCreatesAndEdits(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "/data")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	c, err := Load() // now from the file
	if err != nil || c.DataPath != "/data/gazetea" || !c.AutoUpdate || !c.Parallel || c.Images != "auto" {
		t.Fatalf("%+v, %v", c, err)
	}
	if err := c.SetDataPath(`/new "path"`); err != nil {
		t.Fatal(err)
	}
	c, err = Load()
	if err != nil || c.DataPath != `/new "path"` {
		t.Fatalf("%+v, %v", c, err)
	}
	data, _ := os.ReadFile(c.path)
	if !strings.Contains(string(data), "# Fetch new articles") {
		t.Error("comments lost")
	}
}

func TestOpenLinkIsNotShell(t *testing.T) {
	link := "https://x/$(touch pwned)`id`;'\""
	for _, tmpl := range []string{"printf '<%%s>' %s", `printf '<%%s>' "%s"`} {
		h := Hooks{OpenLink: strings.ReplaceAll(tmpl, "<%%s>", "<%%b>")}
		cmd := h.OpenCommand(link)
		if cmd == nil || strings.Contains(cmd.Args[2], "pwned") || cmd.Args[4] != link {
			t.Errorf("%q", cmd)
		}
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:x", "-flag", ""} {
		if (Hooks{}).OpenCommand(bad) != nil {
			t.Errorf("%q would be opened", bad)
		}
	}
	if len((Hooks{}).OpenCommand("https://x").Args) != 2 {
		t.Error("no default browser")
	}
}
