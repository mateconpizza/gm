package notes

import (
	"context"
	"errors"
	"fmt"

	menu "github.com/mateconpizza/go-fzf"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/editor"
	"github.com/mateconpizza/gm/internal/handler"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/sys/terminal"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/printer"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

var ErrNotesNotFound = errors.New("notes not found")

func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "notes [query]",
		Aliases: []string{"n"},
		Short:   "view notes",
		Example: app.Example(`  $ {cmd} notes <id> or <query>
  $ {cmd} notes --menu --sort favorite
  $ {cmd} notes --sort newest <query>
  $ {cmd} notes edit --tag golang,awesome
  $ {cmd} notes edit --tag golang --tag awesome`),
		RunE: func(cmd *cobra.Command, args []string) error {
			fm, _ := formatter.Lookup("notes")
			p := fm.Menu.Placeholder()

			kb := menucfg.NewBindBuilder().
				WithCommand(app.Command()).
				WithDBName(app.DBBaseName()).
				WithPlaceholder(p.Multi())

			k := app.Menu.Keymaps()
			k.Edit.Enabled = true
			k.EditNotes.Enabled = true
			fm.Menu.Opts = append(fm.Menu.Opts,
				menu.WithLogger(app.Logger().With("op", "select-notes")),
				menu.WithHeaderKeymaps(),
				menu.WithKeybinds(
					kb.New(k.EditNotes.Bind, k.EditNotes.Desc).WithExecute("notes edit"),
					menu.NewKeymap().WithBind(k.Edit.Bind).
						WithDesc("toggle-preview-wrap").
						WithBuiltinAction("toggle-preview-wrap"),
					menu.KeymapToggleAll(),
					menu.KeymapTogglePreview(),
				),
			)

			return command.Execute(
				cmd.Context(),
				args,
				setupMenu(app, fm.Menu.Opts...),
				printNotes,
				handler.WithNotes,
			)
		},
	}

	command.CommonFlags(c, c.PersistentFlags(), app)
	command.FlagPager(c, c.PersistentFlags(), app)
	c.AddCommand(newEditNotesCmd(app))

	return c
}

func newEditNotesCmd(app *application.App) *cobra.Command {
	return &cobra.Command{
		Use:   "edit [query]",
		Short: "edit notes with text editor",
		RunE: func(cmd *cobra.Command, args []string) error {
			fm, _ := formatter.Lookup("notes")
			fm.Menu.Opts = append(fm.Menu.Opts,
				menu.WithKeybinds(menu.KeymapTogglePreview()),
				menu.WithLogger(app.Logger().With("op", "edit-notes")),
				menu.WithHeaderKeymaps(),
				menu.WithKeybinds(
					menu.NewKeymap().WithBind(app.Menu.Keymaps().Edit.Bind).
						WithDesc("toggle-preview-wrap").
						WithBuiltinAction("toggle-preview-wrap"),
					menu.KeymapToggleAll(),
					menu.KeymapTogglePreview(),
				),
			)

			return command.Execute(
				cmd.Context(),
				args,
				setupMenu(app, fm.Menu.Opts...),
				handler.Edit(cmd.Context(), editor.NewNotesStrategy().
					WithRepoName(app.DBBaseName())))
		},
	}
}

func printNotes(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
	if len(bs) == 0 {
		return ErrNotesNotFound
	}

	// if piped, print raw notes
	if terminal.StdoutPiped() {
		for _, b := range bs {
			if b.Notes == "" {
				continue
			}

			fmt.Fprintln(d.Console().Writer(), b.Notes)
		}
		return nil
	}

	return printer.Notes(ctx, d.Console(), bs)
}

func setupMenu(app *application.App, opts ...menu.Option) *menu.Menu[*bookmark.Bookmark] {
	p := app.UI.Formatter().Menu.Placeholder()
	return picker.NewWithFormatter(app, app.UI.Formatter(), append(
		opts,
		menu.WithMultiSelection(),
		menu.WithHeader("select record/s"),
		menu.WithBorderLabel(" notes "),
		menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), "notes", p.Single())),
	)...)
}
