// Package cli is gazetea's command line.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kyrenaios/gazetea/internal/config"
	"github.com/kyrenaios/gazetea/internal/feed"
	"github.com/kyrenaios/gazetea/internal/importer"
	"github.com/kyrenaios/gazetea/internal/library"
	"github.com/kyrenaios/gazetea/internal/ui"
	"github.com/kyrenaios/gazetea/internal/version"
)

const maxLog = 1 << 20

func setupLog() (io.Closer, error) {
	if err := os.MkdirAll(config.LogDir(), 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(config.LogDir(), config.App+".log")
	if st, err := os.Stat(path); err == nil && st.Size() > maxLog {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(f, nil)))
	return f, nil
}

func Run() error {
	log, err := setupLog()
	if err != nil {
		return err
	}
	defer log.Close()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return root(cfg).ExecuteContext(ctx)
}

func root(cfg *config.Config) *cobra.Command {
	var noHooks bool
	// withLib opens the library only for the commands that need it.
	withLib := func(run func(cmd *cobra.Command, l *library.Library, args []string) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			l, err := library.Open(cfg.DataPath)
			if err != nil {
				return err
			}
			return run(cmd, l, args)
		}
	}

	r := &cobra.Command{
		Use:           "gazetea",
		Short:         "A feed reader for the terminal, with pictures",
		Version:       version.Version,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if noHooks {
				cfg.Hooks = config.Hooks{}
			}
			// The hook may sync the library, so open it afterwards.
			config.RunShell("before_tui", cfg.Hooks.BeforeTUI)
			defer config.RunShell("after_tui", cfg.Hooks.AfterTUI)
			return withLib(func(_ *cobra.Command, l *library.Library, _ []string) error {
				return ui.Run(cfg, l)
			})(cmd, args)
		},
	}
	r.Flags().BoolVar(&noHooks, "no-hooks", false, "don't run the hooks from the config file")

	r.AddCommand(&cobra.Command{
		Use: "list", Short: "List all categories and feeds", Args: cobra.NoArgs,
		RunE: withLib(func(cmd *cobra.Command, l *library.Library, _ []string) error {
			for _, c := range l.Categories {
				cmd.Println(c.Title())
				for _, f := range c.Feeds {
					cmd.Printf("  %s (%d/%d unread)\n    %s\n", f.Title, f.Unread, len(f.Entries), f.FeedURL)
					if f.LastError != "" {
						cmd.Printf("    last update failed: %s\n", f.LastError)
					}
				}
			}
			return nil
		}),
	})

	r.AddCommand(&cobra.Command{
		Use: "add URL [CATEGORY]", Short: "Subscribe to a feed, or to the feed a web page names", Args: cobra.RangeArgs(1, 2),
		RunE: withLib(func(cmd *cobra.Command, l *library.Library, args []string) error {
			category := library.DefaultCategory
			if len(args) > 1 {
				category = args[1]
			}
			if err := feed.CheckURL(args[0]); err != nil {
				return fmt.Errorf("%w\nUsage: gazetea add URL [CATEGORY]", err)
			}
			res, err := feed.Discover(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if err := l.AddFeed(res.Feed, category); err != nil {
				return err
			}
			n, err := feed.Apply(l, feed.Done{Feed: res.Feed, Result: res})
			if err != nil {
				return err
			}
			cmd.Printf("Added %s to %s, with %d articles\n", res.Feed.Title, strings.TrimSpace(res.Feed.Category), n)
			return nil
		}),
	})

	r.AddCommand(&cobra.Command{
		Use: "update", Short: "Fetch new articles from all feeds", Args: cobra.NoArgs,
		RunE: withLib(func(cmd *cobra.Command, l *library.Library, _ []string) error {
			var feeds []*library.Feed
			for f := range l.Feeds() {
				feeds = append(feeds, f)
			}
			var updated, skipped, failed, total int
			for d := range feed.UpdateAll(cmd.Context(), feeds, cfg.Parallel, false) {
				n, err := feed.Apply(l, d)
				total += n
				switch {
				case d.Skipped:
					skipped++
					cmd.Printf("Skipped %s (checked a moment ago)\n", d.Feed.Title)
				case err != nil:
					failed++
					cmd.Printf("Failed  %s: %v\n", d.Feed.Title, err)
				default:
					updated++
					cmd.Printf("Updated %s (%d new)\n", d.Feed.Title, n)
				}
			}
			cmd.Printf("%d updated, %d skipped, %d failed, %d new articles\n", updated, skipped, failed, total)
			if failed > 0 {
				return fmt.Errorf("%d of %d feeds could not be updated", failed, len(feeds))
			}
			return nil
		}),
	})

	var yes bool
	del := &cobra.Command{
		Use: "delete FEED", Short: "Delete a feed and its articles, by title, address or slug", Args: cobra.ExactArgs(1),
		RunE: withLib(func(cmd *cobra.Command, l *library.Library, args []string) error {
			return deleteFeed(cmd, l, args[0], yes)
		}),
	}
	del.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask, if only one feed matches")
	r.AddCommand(del)

	var feedsOnly bool
	imp := &cobra.Command{
		Use:   "import FILE.opml | import bulletty [PATH]",
		Short: "Import feeds from an OPML file or from bulletty",
		Long: `Import feeds from an OPML file, or from bulletty.

"gazetea import bulletty" finds bulletty's library through its config file and
copies feeds, articles, read state and Read Later. The theme and widths come
along when gazetea has no feeds yet. bulletty's files are only read, and
importing again adds only what's missing.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: withLib(func(cmd *cobra.Command, l *library.Library, args []string) error {
			if args[0] != "bulletty" {
				if len(args) > 1 {
					return fmt.Errorf("one OPML file at a time")
				}
				s, err := importer.OPML(l, args[0])
				if err != nil {
					return err
				}
				cmd.Printf("%d feeds imported, %d already here. Run \"gazetea update\" to fetch their articles.\n", s.Feeds, s.Known)
				return nil
			}
			path := ""
			if len(args) > 1 {
				path = config.ExpandHome(args[1])
			} else if path = importer.FindBulletty(); path == "" {
				return fmt.Errorf("no bulletty library found; give its path: gazetea import bulletty PATH")
			}
			s, err := importer.Bulletty(l, path, feedsOnly)
			if err != nil {
				return err
			}
			cmd.Printf("%s, from %s\n", s, path)
			return nil
		}),
	}
	imp.Flags().BoolVar(&feedsOnly, "feeds-only", false, "from bulletty, import only the subscriptions")
	r.AddCommand(imp)

	r.AddCommand(&cobra.Command{
		Use: "export FILE.opml", Short: "Export all feeds to an OPML file", Args: cobra.ExactArgs(1),
		RunE: withLib(func(_ *cobra.Command, l *library.Library, args []string) error {
			return importer.ExportOPML(l, args[0])
		}),
	})

	themes := func() string { return filepath.Join(cfg.DataPath, "themes") }
	dirs := &cobra.Command{
		Use: "dirs", Short: "Show where gazetea keeps its files", Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			cmd.Printf("Library: %s\nThemes:  %s\nConfig:  %s\nLogs:    %s\nImages:  %s\n",
				cfg.DataPath, themes(), config.ConfigDir(), config.LogDir(), config.CacheDir())
		},
	}
	show := func(use, short string, path func() string) *cobra.Command {
		return &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, Run: func(cmd *cobra.Command, _ []string) { cmd.Println(path()) }}
	}
	dirs.AddCommand(
		&cobra.Command{
			Use: "library [PATH]", Short: "Show the library's path, or use another one", Args: cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				if len(args) == 0 {
					cmd.Println(cfg.DataPath)
					return nil
				}
				p, err := filepath.Abs(config.ExpandHome(args[0]))
				if err != nil {
					return err
				}
				if err := os.MkdirAll(p, 0o755); err != nil {
					return err
				}
				if err := cfg.SetDataPath(p); err != nil {
					return err
				}
				cmd.Printf("The library is now %s. Existing files were not moved.\n", p)
				return nil
			},
		},
		show("themes", "Show the path for your own themes", themes),
		show("local-config", "Show the config path", config.ConfigDir),
		show("logs", "Show the log path", config.LogDir),
	)
	r.AddCommand(dirs)
	r.SetOut(os.Stdout)
	return r
}

func deleteFeed(cmd *cobra.Command, l *library.Library, ident string, yes bool) error {
	var exact, close []*library.Feed
	low := strings.ToLower(ident)
	for f := range l.Feeds() {
		if f.Slug == ident || f.FeedURL == ident || f.URL == ident || strings.EqualFold(f.Title, ident) {
			exact = append(exact, f)
		} else if strings.Contains(strings.ToLower(f.Title+"\n"+f.FeedURL+"\n"+f.Slug), low) {
			close = append(close, f)
		}
	}
	found := exact
	if len(found) == 0 {
		found = close
	}
	if len(found) == 0 {
		return fmt.Errorf("no feed matches %q; see \"gazetea list\"", ident)
	}
	in := bufio.NewScanner(cmd.InOrStdin())
	f := found[0]
	if len(found) > 1 {
		for i, f := range found {
			cmd.Printf("%d. %s (%s)\n", i+1, f.Title, f.FeedURL)
		}
		cmd.Print("Delete which one? ")
		in.Scan()
		n, err := strconv.Atoi(strings.TrimSpace(in.Text()))
		if err != nil || n < 1 || n > len(found) {
			return fmt.Errorf("nothing deleted")
		}
		f = found[n-1]
	} else if !yes {
		cmd.Printf("Delete %s and its %d articles? [y/N] ", f.Title, len(f.Entries))
		in.Scan()
		if a := strings.ToLower(strings.TrimSpace(in.Text())); a != "y" && a != "yes" {
			return fmt.Errorf("nothing deleted")
		}
	}
	if err := l.DeleteFeed(f); err != nil {
		return err
	}
	cmd.Printf("Deleted %s\n", f.Title)
	return nil
}
