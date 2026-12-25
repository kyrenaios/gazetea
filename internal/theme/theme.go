// Package theme holds the base16 color themes.
package theme

import (
	"embed"
	"fmt"
	"image/color"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

//go:embed themes/*.toml
var builtin embed.FS

const Default = "bulletty"

// Theme is a base16 color scheme. Base[0] to Base[7] run from background to
// foreground, Base[8] to Base[15] are accents.
type Theme struct {
	Name string
	Base [16]color.RGBA
}

// Hex returns color i as #rrggbb.
func (t *Theme) Hex(i int) string {
	c := t.Base[i]
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func parse(data []byte) (*Theme, error) {
	raw := map[string]any{}
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	t := &Theme{}
	t.Name, _ = raw["scheme"].(string)
	if t.Name == "" {
		return nil, fmt.Errorf("no scheme name")
	}
	for i := range t.Base {
		key := fmt.Sprintf("base%02X", i)
		s, _ := raw[key].(string)
		if s == "" {
			s, _ = raw[strings.ToLower(key)].(string)
		}
		s = strings.TrimPrefix(s, "#")
		n, err := strconv.ParseUint(s, 16, 32)
		if err != nil || len(s) != 6 {
			return nil, fmt.Errorf("%s = %q is not a color like 1c1c1c", key, s)
		}
		t.Base[i] = color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
	}
	return t, nil
}

// Load returns the built-in themes and those in dir, sorted by name. A theme
// in dir replaces a built-in one of the same name.
func Load(dir string) []*Theme {
	byName := map[string]*Theme{}
	files, _ := builtin.ReadDir("themes")
	for _, f := range files {
		data, _ := builtin.ReadFile("themes/" + f.Name())
		t, err := parse(data)
		if err != nil {
			panic(f.Name() + ": " + err.Error())
		}
		byName[t.Name] = t
	}
	own, _ := filepath.Glob(filepath.Join(dir, "*.toml"))
	for _, f := range own {
		data, err := os.ReadFile(f)
		if err == nil {
			var t *Theme
			if t, err = parse(data); err == nil {
				byName[t.Name] = t
			}
		}
		if err != nil {
			slog.Error("theme not loaded", "file", f, "err", err)
		}
	}
	var out []*Theme
	for _, t := range byName {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Find returns the named theme, or the default one.
func Find(all []*Theme, name string) *Theme {
	var def *Theme
	for _, t := range all {
		if t.Name == name {
			return t
		}
		if t.Name == Default {
			def = t
		}
	}
	return def
}
