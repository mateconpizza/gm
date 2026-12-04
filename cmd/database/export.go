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
		command.CommonFlags(cmd, cmd.Flags(), app)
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

type flagsMarkdown struct {
	Type, Summary, Glyphs string
}

func newExportMarkdownCmd(app *application.App) *cobra.Command {
	var f flagsMarkdown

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
					Glyphs:  f.Glyphs,
					Summary: f.Summary,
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

	registerMarkdownFlags(c, &f)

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
	fm := app.UI.Formatter()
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

func registerMarkdownFlags(c *cobra.Command, fm *flagsMarkdown) {
	f := c.Flags()
	fn := func(s []string) string { return command.WrapAtWidth(s, 60) }

	s := command.OptionsOf(bookio.SupportedSummary...)
	f.StringVarP(&fm.Summary, "summary", "S", bookio.DefaultSummary, fn(s.Names()))
	command.FlagCompletion(c, "summary", s)

	g := command.OptionsOf(bookio.SupportedGlyphs...)
	f.StringVarP(&fm.Glyphs, "glyphs", "g", bookio.DefaultGlyphs, fn(g.Names()))
	command.FlagCompletion(c, "glyphs", g)

	t := command.OptionsOf(bookio.SupportedTypes...)
	f.StringVar(&fm.Type, "type", bookio.DefaultType, "")
	command.FlagCompletion(c, "type", t)
	_ = f.MarkHidden("type")

	command.HideFlag(c, "force", "yes")

	c.PreRunE = command.ChainHooks(
		command.HookOptValidation("summary", s),
		command.HookOptValidation("glyphs", g),
		command.HookOptValidation("type", t),
	)
}
