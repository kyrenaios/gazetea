package ui

import (
	"runtime/debug"
	"strings"

	"github.com/kyrenaios/gazetea/internal/render"
	"github.com/kyrenaios/gazetea/internal/version"
)

// licenses holds the license of every module that's built into gazetea.
// TestLicenses checks that none is missing.
var licenses = map[string]string{
	"charm.land/bubbles/v2":                           "MIT",
	"charm.land/bubbletea/v2":                         "MIT",
	"charm.land/lipgloss/v2":                          "MIT",
	"github.com/JohannesKaufmann/dom":                 "MIT",
	"github.com/JohannesKaufmann/html-to-markdown/v2": "MIT",
	"github.com/alecthomas/chroma/v2":                 "MIT",
	"github.com/atotto/clipboard":                     "BSD-3-Clause",
	"github.com/bits-and-blooms/bitset":               "BSD-3-Clause",
	"github.com/charmbracelet/colorprofile":           "MIT",
	"github.com/charmbracelet/ultraviolet":            "MIT",
	"github.com/charmbracelet/x/ansi":                 "MIT",
	"github.com/charmbracelet/x/term":                 "MIT",
	"github.com/charmbracelet/x/termios":              "MIT",
	"github.com/charmbracelet/x/windows":              "MIT",
	"github.com/clipperhouse/displaywidth":            "MIT",
	"github.com/clipperhouse/uax29/v2":                "MIT",
	"github.com/dlclark/regexp2/v2":                   "MIT",
	"github.com/gosimple/slug":                        "MPL-2.0",
	"github.com/gosimple/unidecode":                   "Apache-2.0",
	"github.com/lucasb-eyer/go-colorful":              "MIT",
	"github.com/mattn/go-runewidth":                   "MIT",
	"github.com/mmcdole/gofeed":                       "MIT",
	"github.com/mmcdole/goxpp/v2":                     "MIT",
	"github.com/muesli/cancelreader":                  "MIT",
	"github.com/pelletier/go-toml/v2":                 "MIT",
	"github.com/rivo/uniseg":                          "MIT",
	"github.com/spf13/cobra":                          "Apache-2.0",
	"github.com/spf13/pflag":                          "BSD-3-Clause",
	"github.com/xo/terminfo":                          "MIT",
	"github.com/yuin/goldmark":                        "MIT",
	"golang.org/x/image":                              "BSD-3-Clause",
	"golang.org/x/net":                                "BSD-3-Clause",
	"golang.org/x/sync":                               "BSD-3-Clause",
	"golang.org/x/sys":                                "BSD-3-Clause",
	"golang.org/x/term":                               "BSD-3-Clause",
	"golang.org/x/text":                               "BSD-3-Clause",
}

const (
	homepage = "https://github.com/kyrenaios/gazetea"
	bulletty = "https://github.com/CrociDB/bulletty"
)

// aboutLinks are what the links in the About tab lead to.
var aboutLinks = []string{homepage, bulletty}

func aboutLines(s skin, w int) []line {
	info, ok := debug.ReadBuildInfo()
	heading := func(t string) line { return line{{Text: t, Style: style{FG: s.accent, Bold: true}}} }
	out := []line{
		{{Text: "\uf0f4  gazetea " + version.Version, Style: style{FG: s.accent, Bold: true}}},
		{{Text: "A feed reader for the terminal, with pictures"}},
		{{Text: homepage, Style: style{FG: s.dim, Underline: true, Link: 1}}},
		nil,
		{{Text: "© 2026 Philopsos Kyrenaios · MIT License", Style: style{FG: s.dim}}},
		nil,
		heading("Inspired by bulletty"),
	}
	out = append(out, render.Wrap(line{{Text: "gazetea is a rewrite of bulletty, the feed reader by Bruno Croci. " +
		"The idea, the way articles are stored and the themes come from there."}}, w)...)
	out = append(out,
		line{{Text: bulletty, Style: style{FG: s.dim, Underline: true, Link: 2}}},
		line{{Text: "© Bruno Croci · MIT License", Style: style{FG: s.dim}}},
		nil,
		heading("Open source components"))
	row := func(name, license string) {
		room := max(1, w-render.Width(license)-1)
		l := line{{Text: name}}.Truncate(room)
		out = append(out, append(l, span{Text: strings.Repeat(" ", max(1, w-l.Width()-render.Width(license)))},
			span{Text: license, Style: style{FG: s.faint}}))
	}
	row("Go", "BSD-3-Clause")
	if ok {
		for _, d := range info.Deps {
			if l := licenses[d.Path]; l != "" {
				row(d.Path, l)
			}
		}
	}
	return out
}
