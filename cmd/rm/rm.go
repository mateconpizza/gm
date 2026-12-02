package rm

import (
	menu "github.com/mateconpizza/go-fzf"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/dbops"
	"github.com/mateconpizza/gm/internal/handler"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "rm [query]",
		Aliases: []string{"remove"},
		Short:   "remove bookmark",
		Example: app.Example(`  $ {cmd} rm <id> or <query>
  $ {cmd} rm --menu --sort favorite
  $ {cmd} rm --tag golang,awesome
  $ {cmd} rm --tag golang --tag awesome`),
		RunE: func(cmd *cobra.Command, args []string) error {
			fm := app.Formatter()

			m := picker.NewWithFormatter(
				app,
				fm,
				menu.WithLogger(app.Logger().With("op", "rm-bookmarks")),
				menu.WithMultiSelection(),
				menu.WithHeader("select record/s"),
				menu.WithHeaderLabel(" deletion "),
				menu.WithHeaderKeymaps(),
				menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), fm.Menu.Placeholder().Single())),
				menu.WithKeybinds(menu.KeymapToggleAll(), menu.KeymapTogglePreview()),
			)

			return command.Execute(cmd.Context(), args, m, handler.Remove)
		},
	}
	f := c.Flags()
	command.FlagMenu(c, f, app)
	command.FlagQuery(c, f, app)
	command.FlagOutput(c, f, app, app.Format(), command.OptionsOf(formatter.Formatters()...))
	command.FlagSort(c, f, app, command.NewOptions(bookmark.SortAliases()))
	command.FlagFilter(c, f, app, command.NewOptions(bookmark.FilterAliases()))

	c.AddCommand(
		newDatabaseRemoveCmd(app),
		newBackupRemoveCmd(app),
	)
	return c
}

func newBackupRemoveCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "backup",
		Short:   "remove one or more backups",
		Aliases: []string{"b", "bk"},
		Example: app.Example(`  $ {cmd} rm backup
  $ {cmd} rm bk --db work
  $ {cmd} rm backup --yes`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, dbops.RemoveBackups)
		},
	}
	c.Flags().BoolVar(&app.Flags.All, "show-all", false, "show all backups")
	command.HideFlag(c, "reverse")
	return c
}

func newDatabaseRemoveCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "database",
		Aliases: []string{"db", "d"},
		Short:   "remove a database",
		Example: app.Example(`  $ {cmd} rm db --db {db}
  $ {cmd} rm db --yes`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, handler.RemoveRepos)
		},
	}
	command.FlagMenu(c, c.Flags(), app)
	command.HideFlag(c, "reverse")
	return c
}
