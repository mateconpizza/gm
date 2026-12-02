package edit

import (
	menu "github.com/mateconpizza/go-fzf"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/editor"
	"github.com/mateconpizza/gm/internal/handler"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "edit [query]",
		Aliases: []string{"e"},
		Short:   "edit bookmark",
		Example: app.Example(`  $ {cmd} edit <id> or <query>
  $ {cmd} edit --menu --sort favorite
  $ {cmd} edit --tag golang,awesome
  $ {cmd} edit --tag golang --format json # yaml, notes
  $ {cmd} edit --tag golang --tag awesome`),
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app)
			return command.Execute(cmd.Context(), args, m, handler.Edit(cmd.Context(), newStrategy(app)))
		},
	}

	f := c.Flags()
	command.FlagMenu(c, f, app)
	command.FlagQuery(c, f, app)
	command.FlagsFormat(c, app, "bookmark", command.NewOptions(editor.FormatAliases()))
	command.FlagOutput(c, f, app, app.Format(), command.OptionsOf(formatter.Formatters()...))
	command.FlagSort(c, f, app, command.NewOptions(bookmark.SortAliases()))
	command.FlagFilter(c, f, app, command.NewOptions(bookmark.FilterAliases()))

	return c
}

func newStrategy(app *application.App) editor.EditStrategy {
	f, _ := command.NewOptions(editor.FormatAliases()).Resolve(app.Flags.Format)

	switch f {
	case "json":
		return editor.NewJSONStrategy()
	case "yaml":
		return editor.NewYAMLStrategy()
	case "notes":
		return editor.NewNotesStrategy().
			WithRepoName(app.DBBaseName())
	default:
		return editor.NewBookmarkStrategy().
			WithRepoName(app.DBBaseName()).
			WithAppName(app.Name).
			WithAppVersion(app.Version()).
			WithSpinner(handler.NewSpinner(app.Flags.Color))
	}
}

func setupMenu(app *application.App) *menu.Menu[*bookmark.Bookmark] {
	fm := app.Formatter()
	p := fm.Menu.Placeholder()

	kb := menucfg.NewBindBuilder().
		WithCommand(app.Command()).
		WithDBName(app.DBBaseName()).
		WithPlaceholder(p.Multi())

	k := app.Menu.Keymaps()
	k.Edit.Enabled = true

	return picker.NewWithFormatter(
		app, fm,
		menu.WithLogger(app.Logger().With("op", "edit-bookmarks")),
		menu.WithMultiSelection(),
		menu.WithPreviewWindow(picker.PreviewWindowArg(app.Menu.Preview)),
		menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), p.Single())),
		menu.WithKeybinds(
			kb.New(k.EditNotes.Bind, "notes").WithExecute("edit notes"),
			kb.Builtin(k.ToggleAll, menu.KeybindActionToggleAll),
			kb.Builtin(k.Preview, menu.KeybindActionTogglePreview),
			kb.NewKeymap().WithBind(menu.KeyTab).WithDesc("toggle-select"),
		),
		// header
		menu.WithHeader("select record/s"),
		menu.WithHeaderLabel(" edition "),
		menu.WithHeaderKeymaps(),
	)
}
