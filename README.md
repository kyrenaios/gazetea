# gazetea

A feed reader for the terminal, with pictures. It reads RSS, Atom and JSON
feeds, and keeps every article as a Markdown file you can read, sync and back
up yourself.

It's a rewrite of [bulletty](https://github.com/CrociDB/bulletty) in Go, on
[Bubble Tea](https://github.com/charmbracelet/bubbletea).

![An article with a picture of a galaxy, beside the list of feeds](docs/article.webp)

![The articles of a category, with unread ones marked](docs/list.webp)

<sub>The Nord theme. Picture of NGC 4394: ESA/Hubble & NASA, E. Peng, D. Thilker
and the MAUVE-HST Team.</sub>

## Install

```shell
go install .
```

This puts `gazetea` in `~/go/bin`. A [Nerd Font](https://www.nerdfonts.com/)
is needed for the icons.

## Coming from bulletty

Start `gazetea`. If it finds a bulletty library, it offers to import it. Or:

```shell
gazetea import bulletty              # feeds, articles, read state, Read Later
gazetea import bulletty --feeds-only # only the subscriptions
gazetea import bulletty ~/some/path  # a library elsewhere
```

bulletty's files are only read. Importing again adds only what's missing.

## Use

Press `?` on any screen for its keys. The main ones:

| Key | Feeds and articles | In an article |
|---|---|---|
| `j` `k` | move | scroll |
| `Enter` | open | |
| `n` `p` | next, previous feed | next, previous article |
| `Space` | a page down | a page down, then the next article |
| `/` | search | |
| `v` | unread only | |
| `f` | | follow a link by its number |
| `i` | | picture on the full screen |
| `o` `y` | open, copy the link | open, copy the link |
| `L` | read later | read later |
| `r` | read or unread | read or unread |
| `R` `u` | mark all read, undo | |
| `a` `e` | add a feed, rename the selected one | |
| `U` | fetch all feeds | |
| `s` | sort feeds by name or newest article | |
| `t` | theme | theme |
| `<` `>` | tree width | text width |

The mouse works too: click links and pictures, or turn the wheel.

```
gazetea add URL [CATEGORY]   subscribe to a feed or a site that names one
gazetea list                 list all feeds
gazetea update               fetch new articles, for cron
gazetea delete FEED          delete a feed and its articles
gazetea import FILE.opml     import feeds
gazetea export FILE.opml     export feeds
gazetea dirs                 where everything is
```

## Pictures

Pictures are drawn with the Kitty graphics protocol (kitty, Ghostty, and st
with the graphics patch), Sixel or iTerm2 images. Other terminals show a coarse
version made of colored blocks. SVG pictures show their description.

Inside tmux, Kitty graphics need this in `tmux.conf`:

```
set -g allow-passthrough on
```

If the wrong method is picked, set `images` in the config file.

## Configuration

`~/.config/gazetea/config.toml` is created on the first start and explains
each option. `open_link` is a shell command where `%s` stands for the link. Set
`open_link_terminal = true` if it runs a browser in the terminal, such as w3m.

Your own themes go in the folder `gazetea dirs themes` prints, as
[base16](https://github.com/tinted-theming/home) TOML files like the ones in
`internal/theme/themes`.

## Files

```
~/.local/share/gazetea/categories/<category>/<feed>/.feed.toml
~/.local/share/gazetea/categories/<category>/<feed>/<article>.md
```

This is bulletty's layout, but don't let both programs use one library.

## Test

```shell
go test ./...
# Lay out every article of a real library:
GAZETEA_TEST_LIBRARY=~/.local/share/gazetea go test -run TestLibrary -v ./internal/render
```

## License

[MIT](LICENSE). The themes and some behavior come from bulletty, © Bruno Croci,
also MIT. The About tab of the help (`?`) lists the open source components.
