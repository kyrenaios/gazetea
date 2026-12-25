// Package config reads gazetea's config file and knows where its files live.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const App = "gazetea"

// Hooks are shell commands run at certain points. In OpenLink, %s stands for
// the link.
type Hooks struct {
	BeforeTUI string `toml:"before_tui"`
	AfterTUI  string `toml:"after_tui"`
	OpenLink  string `toml:"open_link"`
	// OpenLinkTerminal hands the terminal to OpenLink until it exits, for
	// browsers such as w3m that run inside the terminal.
	OpenLinkTerminal bool `toml:"open_link_terminal"`
}

type Config struct {
	DataPath        string `toml:"datapath"`
	AutoUpdate      bool   `toml:"tui_auto_update"`
	Parallel        bool   `toml:"parallel_feed_updates"`
	HideUnreadCount bool   `toml:"hide_unread_count"`
	// Images is auto, kitty, sixel, iterm2, halfblocks or off.
	Images string `toml:"images"`
	Hooks  Hooks  `toml:"hooks"`

	path string
}

const template = `# Where feeds and articles are stored.
datapath = %s

# Fetch new articles when gazetea starts.
tui_auto_update = true

# Fetch up to 16 feeds at once.
parallel_feed_updates = true

# Hide the unread counts.
hide_unread_count = false

# How to draw images: auto, kitty, sixel, iterm2, halfblocks or off.
images = "auto"

[hooks]
# before_tui = "some-command"
# after_tui = "some-command"
# open_link = "firefox %%s"
# Set this when open_link runs a browser inside the terminal, such as w3m.
# open_link_terminal = true
`

func xdg(env, fallback string) string {
	if v := os.Getenv(env); filepath.IsAbs(v) {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback)
}

func ConfigDir() string { return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), App) }
func DataDir() string   { return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), App) }
func CacheDir() string  { return filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), App) }
func LogDir() string    { return filepath.Join(xdg("XDG_STATE_HOME", ".local/state"), App) }

// BullettyConfig is where bulletty keeps its config file.
func BullettyConfig() string {
	return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "bulletty", "config.toml")
}

// BullettyData is where bulletty keeps its library unless told otherwise.
func BullettyData() string {
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "bulletty")
}

// ExpandHome replaces a leading ~ with the home directory.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[1:])
	}
	return p
}

// Load reads the config file, creating it with the defaults when missing.
func Load() (*Config, error) {
	c := &Config{
		DataPath: DataDir(), AutoUpdate: true, Parallel: true, Images: "auto",
		path: filepath.Join(ConfigDir(), "config.toml"),
	}
	data, err := os.ReadFile(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
			return nil, err
		}
		text := fmt.Sprintf(template, strconv.Quote(c.DataPath))
		return c, os.WriteFile(c.path, []byte(text), 0o644)
	}
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("%s: %w", c.path, err)
	}
	c.DataPath = ExpandHome(c.DataPath)
	if c.DataPath == "" {
		c.DataPath = DataDir()
	}
	switch c.Images {
	case "":
		c.Images = "auto"
	case "auto", "kitty", "sixel", "iterm2", "halfblocks", "off":
	default:
		return nil, fmt.Errorf("%s: images = %q is not one of auto, kitty, sixel, iterm2, halfblocks, off", c.path, c.Images)
	}
	return c, nil
}

var dataPathLine = regexp.MustCompile(`(?m)^[ \t]*datapath[ \t]*=.*$`)

// SetDataPath stores a new library path, leaving the rest of the file alone.
func (c *Config) SetDataPath(p string) error {
	data, err := os.ReadFile(c.path)
	if err != nil {
		return err
	}
	line := "datapath = " + strconv.Quote(p)
	text := string(data)
	if dataPathLine.MatchString(text) {
		text = dataPathLine.ReplaceAllLiteralString(text, line)
	} else {
		text = line + "\n" + text
	}
	c.DataPath = p
	return os.WriteFile(c.path, []byte(text), 0o644)
}
