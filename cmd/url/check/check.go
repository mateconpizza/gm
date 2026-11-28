// Package check provides bookmark health verification and maintenance.
package check

import (
	"log/slog"
	"strings"

	menu "github.com/mateconpizza/go-fzf"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/handler"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

func NewCheckCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "check",
		Short: "check URLs HTTP status",
		Example: app.Example(`  $ {cmd} url check
  $ {cmd} url check -c 200,400
  $ {cmd} url check -c 2,4
  $ {cmd} url check --code 404,403`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Execute(
				cmd.Context(),
				args,
				setupMenu(app, " bookmark status ", app.Logger().With("op", "bookmark-status")),
				handler.HTTPStatusCheck,
				handler.WithStatusCode(app.Flags.Field),
			)
		},
	}

	fields := []string{"200", "300", "400", "500"}
	c.Flags().StringVarP(&app.Flags.Field, "code", "c", "", "filter status code: "+strings.Join(fields, ", "))

	command.FlagSort(c, app, bookmark.SortSupported)
	command.FlagMenu(c, app)
	command.FlagsFilter(c, app)
	command.FlagOutput(c, app, app.Format(), formatter.ValidFormats())
	command.FlagCompletion(c, "code", func(cmd *cobra.Command) ([]string, error) {
		return fields, nil
	})

	c.AddCommand(newUpdateCmd(app))

	return c
}

func newUpdateCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "update [id|query]",
		Short: "update metadata: title, desc, tags",
		RunE: func(cmd *cobra.Command, args []string) error {
			m := setupMenu(app, " update metadata ", app.Logger().With("op", "bookmark-metadata"))
			return command.Execute(cmd.Context(), args, m, handler.UpdateMetadata)
		},
	}

	command.FlagSort(c, app, bookmark.SortSupported)
	command.FlagMenu(c, app)
	command.FlagsFilter(c, app)
	command.FlagOutput(c, app, app.Format(), formatter.ValidFormats())

	return c
}

func NewStatusCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "status",
		Short: "filter bookmarks by HTTP status code",
		Example: app.Example(`  $ {cmd} url status
  $ {cmd} url status -c 200,400
  $ {cmd} url status -c 2,4
  $ {cmd} url status --code 404,403`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Execute(
				cmd.Context(),
				args,
				nil,
				handler.HTTPStatus,
				handler.WithStatusCode(app.Flags.Field),
			)
		},
	}

	fields := []string{"200", "300", "400", "500"}
	c.Flags().StringVarP(&app.Flags.Field, "code", "c", "", "filter status code: "+strings.Join(fields, ", "))

	command.FlagCompletion(c, "code", func(cmd *cobra.Command) ([]string, error) {
		return fields, nil
	})

	return c
}

func setupMenu(app *application.App, label string, l *slog.Logger) *menu.Menu[*bookmark.Bookmark] {
	fm := app.Formatter()
	p := fm.Menu.Placeholder()

	return picker.NewWithFormatter(
		app,
		fm,
		menu.WithLogger(l),
		menu.WithMultiSelection(),
		menu.WithHeader("select record/s"),
		menu.WithHeaderLabel(label),
		menu.WithHeaderKeymaps(),
		menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), p.Single())),
		menu.WithKeybinds(
			menu.KeymapTogglePreview(),
			menu.KeymapToggleAll(),
		),
	)
}
