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
  $ {cmd} yank --menu --sort favorite
  $ {cmd} yank --tag golang
  $ {cmd} yank -t golang,awesome
  $ {cmd} yank -f json -F favorite`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Execute(cmd.Context(), args, setupMenu(app), handler.Yank)
		},
	}
	f := c.Flags()
	command.FlagMenu(c, f, app)
	command.FlagsFormat(c, app, "", command.OptionsOf("json", "yaml"))
	command.FlagQuery(c, f, app)
	command.FlagOutput(c, f, app, app.Format(), command.OptionsOf(formatter.Formatters()...))
	command.FlagSort(c, f, app, command.NewOptions(bookmark.SortAliases()))
	command.FlagFilter(c, f, app, command.NewOptions(bookmark.FilterAliases()))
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
