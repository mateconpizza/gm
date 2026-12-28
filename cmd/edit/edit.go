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
  $ {cmd} edit --tag golang --format json
  $ {cmd} edit --tag golang --tag awesome`),
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app)
			return command.Execute(cmd.Context(), args, m, handler.Edit(cmd.Context(), newStrategy(app)))
		},
	}
	command.FlagsFormat(c, c.Flags(), app, "bookmark", command.NewOptions(editor.FormatAliases()))
	command.CommonFlags(c, c.Flags(), app)
	c.Flags().StringVar(&app.Flags.Preview, "preview", "", "preview window format")

	c.AddCommand(newFavoriteCmd(app))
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

func setupMenu(app *application.App, opts ...menu.Option) *menu.Menu[*bookmark.Bookmark] {
	fm := app.UI.Formatter()
	p := fm.Menu.Placeholder()

	kb := menucfg.NewBindBuilder().
		WithCommand(app.Command()).
		WithDBName(app.DBBaseName()).
		WithPlaceholder(p.Multi())

	k := app.Menu.Keymaps()
	k.Edit.Enabled = true

	opts = append(opts,
		menu.WithLogger(app.Logger().With("op", "edit-bookmarks")),
		menu.WithMultiSelection(),
		menu.WithPreviewWindow(picker.PreviewWindowArg(app.Menu.Preview)),
		menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), p.Single(), "--preview="+app.Flags.Preview)),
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

	return picker.NewWithFormatter(app, fm, opts...)
}

func newFavoriteCmd(_ *application.App) *cobra.Command {
	return &cobra.Command{
		Use:     "favorite",
		Short:   "toggle bookmark as favorite",
		Aliases: []string{"f", "fav"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return application.ErrNotImplementedYet
		},
	}
}
