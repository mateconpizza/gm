package yank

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
		Use:     "yank [query]",
		Aliases: []string{"copy", "y"},
		Short:   "copy URL",
		Example: app.Example(`  $ {cmd} yank <query>
  $ {cmd} yank --menu
  $ {cmd} yank --menu --sort favorite
  $ {cmd} yank --tag golang
  $ {cmd} yank --tag golang,awesome
  $ {cmd} yank --json <query>`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Execute(cmd.Context(), args, setupMenu(app), handler.Yank)
		},
	}

	c.Flags().BoolVarP(&app.Flags.JSON, "json", "j", false, "yank as JSON")
	command.FlagSort(c, app, bookmark.SortSupported)
	command.FlagMenu(c, app)
	command.FlagsFilter(c, app)
	command.FlagOutput(c, app, app.Format(), formatter.ValidFormats())

	return c
}

func setupMenu(app *application.App) *menu.Menu[*bookmark.Bookmark] {
	keys := app.Menu.Keymaps()
	keys.Yank.Hidden = false

	fm := app.Formatter()
	p := fm.Menu.Placeholder()
	kb := menucfg.NewBindBuilder().
		WithCommand(app.Command()).
		WithDBName(app.DBBaseName()).
		WithPlaceholder(p.Multi())

	return picker.NewWithFormatter(
		app,
		fm,
		menu.WithLogger(app.Logger().With("op", "yank-bookmarks")),
		menu.WithMultiSelection(),
		menu.WithHeader("select record/s"),
		menu.WithHeaderLabel(" yank URL "),
		menu.WithHeaderKeymaps(),
		menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), p.Single())),
		menu.WithKeybinds(
			kb.From(keys.Yank).WithExecute("yank"),
			menu.KeymapToggleAll(),
			menu.KeymapTogglePreview(),
		),
	)
}
