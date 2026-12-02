package open

import (
	menu "github.com/mateconpizza/go-fzf"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/handler"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "open [query]",
		Aliases: []string{"o"},
		Short:   "open in browser",
		Example: app.Example(`  $ {cmd} open <id> or <query>
  $ {cmd} open --menu --sort favorite
  $ {cmd} open --tag golang,awesome
  $ {cmd} open --tag golang --tag awesome`),
		Annotations: command.SkipGitSync,
		RunE: func(cmd *cobra.Command, args []string) error {
			fm := app.Formatter()
			p := fm.Menu.Placeholder()

			kb := menucfg.NewBindBuilder().
				WithCommand(app.Command()).
				WithDBName(app.DBBaseName()).
				WithPlaceholder(p.Multi())

			log := app.Logger().With("op", "open-bookmark")

			m := picker.NewWithFormatter(
				app,
				fm,
				menu.WithLogger(log),
				menu.WithMultiSelection(),
				menu.WithHeaderKeymaps(),
				menu.WithHeader("select record/s"),
				menu.WithHeaderLabel(" open in browser "),
				menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), p.Single())),
				menu.WithKeybinds(
					kb.New(menu.KeyCtrlO, "open-snapshot").WithExecute("archive open"),
					menu.KeymapTogglePreview(),
				),
			)

			return command.Execute(cmd.Context(), args, m, handler.Open)
		},
	}
	f := c.Flags()
	command.FlagMenu(c, f, app)
	command.FlagQuery(c, f, app)
	command.FlagOutput(c, f, app, app.Format(), command.OptionsOf(formatter.Formatters()...))
	command.FlagSort(c, f, app, command.NewOptions(bookmark.SortAliases()))
	command.FlagFilter(c, f, app, command.NewOptions(bookmark.FilterAliases()))
	return c
}
