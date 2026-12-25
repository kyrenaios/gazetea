package ui

import (
	"context"
	"image"
	"log/slog"

	tea "charm.land/bubbletea/v2"

	"github.com/kyrenaios/gazetea/internal/config"
	"github.com/kyrenaios/gazetea/internal/importer"
	"github.com/kyrenaios/gazetea/internal/library"
	"github.com/kyrenaios/gazetea/internal/pics"
	"github.com/kyrenaios/gazetea/internal/theme"
)

type picture struct {
	img  image.Image
	err  error
	done bool
}

type undoStep struct {
	what    string
	entries []*library.Entry
}

// Model is the whole interface.
type Model struct {
	ctx    context.Context
	cfg    *config.Config
	lib    *library.Library
	themes []*theme.Theme
	theme  *theme.Theme

	w, h  int
	cells tea.ImageSupportMsg

	browser
	reader *reader // the open article, if any
	viewer *viewer // the full screen picture, if any
	dialog dialog  // what's in front, if anything

	loader *pics.Loader
	pics   map[string]*picture
	// epoch changes to send all pictures to the terminal again.
	epoch int

	update  *updateRun
	undo    []undoStep
	toast   string
	toastID int
}

func New(ctx context.Context, cfg *config.Config, l *library.Library) *Model {
	m := &Model{
		ctx: ctx, cfg: cfg, lib: l,
		themes: theme.Load(l.ThemesDir()),
		loader: pics.NewLoader(config.CacheDir() + "/images"),
		pics:   map[string]*picture{},
		cells:  tea.ImageSupportMsg{CellWidth: 10, CellHeight: 20},
	}
	m.theme = theme.Find(m.themes, l.Appearance.Theme)
	m.query = newInput()
	m.rebuild()
	return m
}

// Run shows the interface until the user quits.
func Run(cfg *config.Config, l *library.Library) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	protocol, warning := pics.Detect(cfg.Images)
	m := New(ctx, cfg, l)
	go m.loader.Prune()
	if m.empty() {
		m.dialog = newWelcome(importer.FindBulletty())
	}
	m.toast = warning
	_, err := tea.NewProgram(m, tea.WithImageProtocol(protocol)).Run()
	if err != nil {
		slog.Error("interface failed", "err", err)
	}
	return err
}

func (m *Model) empty() bool {
	for range m.lib.Feeds() {
		return false
	}
	return true
}

func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestImageSupport}
	if m.toast != "" {
		cmds = append(cmds, m.say(m.toast))
	}
	if m.cfg.AutoUpdate && m.dialog == nil {
		cmds = append(cmds, m.startUpdate(false))
	}
	return tea.Batch(cmds...)
}
