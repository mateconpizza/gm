package database

import (
	"context"
	"log/slog"
	"os"

	menu "github.com/mateconpizza/go-fzf"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/bookmark/port"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/gitops"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/bookio"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/git"
)

func newExportCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "export [id|query]",
		Short:   "export bookmarks",
		Aliases: []string{"ex", "x"},
	}

	cmds := []func(*application.App) *cobra.Command{
		newExportHTMLCmd,
		newExportJSONCmd,
		newExportYAMLCmd,
		newExportCSVCmd,
		newExportMarkdownCmd,
	}

	for _, newCmd := range cmds {
		cmd := newCmd(app)
		commonFlags(cmd, app)
		c.AddCommand(cmd)
	}

	command.HideFlag(c, "color", "db", "force", "reverse", "verbose", "yes")
	return c
}

func newExportHTMLCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "html [id|query]",
		Short: "export to HTML Netscape",
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app, " export to HTML ", app.Logger().With("op", "export-html"))
			return command.Execute(cmd.Context(), args, m, func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
				return bookio.WriteNetscapeHTML(bs, app.Writer())
			})
		},
	}
	command.HideFlag(c, "force", "yes")
	return c
}

func newExportJSONCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "json [id|query]",
		Short: "export to JSON",
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app, " export to JSON ", app.Logger().With("op", "export-json"))
			return command.Execute(cmd.Context(), args, m, func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
				bj := make([]*bookmark.Record, 0, len(bs))
				for i := range bs {
					bj = append(bj, bs[i].Record())
				}
				return bookio.WriteJSON(os.Stdout, &bj)
			})
		},
	}
	command.HideFlag(c, "force", "yes")
	return c
}

func newExportCSVCmd(app *application.App) *cobra.Command {
	f := append([]string{"all"}, bookmark.Fields()...)
	opts := command.OptionsOf(f...)
	c := &cobra.Command{
		Use:     "csv [id|query]",
		Short:   "export to CSV",
		PreRunE: command.HookOptValidation("fields", opts),
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app, " export to CSV ", app.Logger().With("op", "export-csv"))
			return command.Execute(cmd.Context(), args, m, func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
				return bookio.WriteCSV(os.Stdout, bs, bookio.ParseCSVFields(app.Flags.Field))
			})
		},
	}
	command.FlagFields(c, c.Flags(), app, opts)
	command.HideFlag(c, "force", "yes")
	return c
}

func newExportMarkdownCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "markdown [id|query]",
		Short:   "export to Markdown",
		Aliases: []string{"readme", "md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app, " export to Markdown ", app.Logger().With("op", "export-markdown"))
			return command.Execute(cmd.Context(), args, m, func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
				r, err := d.Repository()
				if err != nil {
					return err
				}
				defer r.Close()

				stats := git.NewRepoStats()
				if err := r.Stats(ctx, stats); err != nil {
					return err
				}

				app.Git.Readme = &git.Readme{
					Enabled: true,
					Glyphs:  app.Flags.Glyphs,
					Summary: app.Flags.Summary,
				}

				return gitops.NewReadmeFile(
					os.Stdout,
					gitops.ReadmeOpts(app, r.BaseName()),
					stats,
					bs,
				)
			})
		},
	}

	flagsMarkdown(c, app)

	return c
}

func newExportYAMLCmd(app *application.App) *cobra.Command {
	return &cobra.Command{
		Use:     "yaml [id|query]",
		Short:   "export to YAML",
		Aliases: []string{"yml"},
		Hidden:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app, " export to YAML ", app.Logger().With("op", "export-yaml"))
			return command.Execute(cmd.Context(), args, m, func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
				return port.WriteYAML(os.Stdout, bs)
			})
		},
	}
}

func setupMenu(app *application.App, label string, l *slog.Logger) *menu.Menu[*bookmark.Bookmark] {
	fm := app.Formatter()
	p := fm.Menu.Placeholder()

	kb := menucfg.NewBindBuilder().
		WithCommand(app.Command()).
		WithDBName(app.DBBaseName()).
		WithPlaceholder(p.Multi())

	k := app.Menu.Keymaps()
	keys := []*menu.Keymap{
		kb.Builtin(k.ToggleAll, menu.KeybindActionToggleAll),
		kb.Builtin(k.Preview, menu.KeybindActionTogglePreview),
		kb.NewKeymap().WithBind(menu.KeyTab).WithDesc("toggle-select"),
	}

	return picker.NewWithFormatter(
		app,
		fm,
		menu.WithLogger(l),
		menu.WithMultiSelection(),
		menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), p.Single())),
		menu.WithPreviewWindow(picker.PreviewWindowArg(app.Menu.Preview)),
		menu.WithKeybinds(keys...),
		menu.WithHeader("select record/s"),
		menu.WithHeaderLabel(label),
		menu.WithHeaderKeymaps(),
	)
}

func flagsMarkdown(c *cobra.Command, app *application.App) {
	f := c.Flags()
	fn := func(s []string) string { return command.WrapAtWidth(s, 60) }

	m := command.OptionsOf(bookio.SupportedSummary...)
	f.StringVarP(&app.Flags.Summary, "summary", "S", bookio.DefaultSummary, fn(m.Names()))
	command.FlagCompletionNew(c, "summary", m)

	g := command.OptionsOf(bookio.SupportedGlyphs...)
	f.StringVarP(&app.Flags.Glyphs, "glyphs", "g", bookio.DefaultGlyphs, fn(g.Names()))
	command.FlagCompletionNew(c, "glyphs", g)

	t := command.OptionsOf(bookio.SupportedTypes...)
	f.StringVar(&app.Flags.Type, "type", bookio.DefaultType, "")
	command.FlagCompletionNew(c, "type", t)
	_ = f.MarkHidden("type")

	command.HideFlag(c, "force", "yes")

	c.PreRunE = command.ChainHooks(
		command.HookOptValidation("summary", m),
		command.HookOptValidation("glyphs", g),
		command.HookOptValidation("type", t),
	)
}

func commonFlags(c *cobra.Command, app *application.App) {
	f := c.Flags()
	command.FlagMenu(c, f, app)
	command.FlagQuery(c, f, app)
	command.FlagOutput(c, f, app, app.Format(), command.OptionsOf(formatter.Formatters()...))
	command.FlagSort(c, f, app, command.NewOptions(bookmark.SortAliases()))
	command.FlagFilter(c, f, app, command.NewOptions(bookmark.FilterAliases()))
}
