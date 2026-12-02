package qrcmd

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	menu "github.com/mateconpizza/go-fzf"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/bookmark/qr"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/handler"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "qr [query]",
		Aliases: []string{"q"},
		Short:   "generate QR",
		Example: app.Example(`  $ {cmd} qr golang
  $ {cmd} qr --menu
  $ {cmd} qr open "github"
  $ {cmd} qr text "https://golang.org" --output go.png
  $ {cmd} qr text "https://golang.org"`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Execute(cmd.Context(), args, setupMenu(app, app.Logger().With("op", "qr-bookmarks")), handler.QR)
		},
	}

	f := c.Flags()
	command.FlagMenu(c, f, app)
	command.FlagQuery(c, f, app)
	command.FlagOutput(c, f, app, app.Format(), command.OptionsOf(formatter.Formatters()...))
	command.FlagSort(c, f, app, command.NewOptions(bookmark.SortAliases()))
	command.FlagFilter(c, f, app, command.NewOptions(bookmark.FilterAliases()))

	c.AddCommand(newOpenCmd(app), newGenQR(app))

	return c
}

func newOpenCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "open [query]",
		Aliases: []string{"q"},
		Short:   "open QR-code image in default viewer",
		Example: app.Example(`  $ {cmd} qr open "golang"
  $ {cmd} qr open --menu
  $ {cmd} qr open --head 10
  $ {cmd} qr open --tag devops
  $ {cmd} qr open "api" --force`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Execute(cmd.Context(), args, setupMenu(app, app.Logger().With("op", "qr-open")), handler.QROpen)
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

func newGenQR(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "text [string]",
		Short:   "generate QR image from text",
		Aliases: []string{"t"},
		Example: app.Example(`  $ {cmd} qr text "https://golang.org"
  $ {cmd} qr text "otpauth://totp/example"
  $ {cmd} qr text "https://golang.org" --output go.png
  $ {cmd} qr text "hello world" --output hello.jpg`),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}

			text := strings.Join(args, " ")
			qrcode := qr.New(text)
			if err := qrcode.Generate(); err != nil {
				return err
			}

			if app.Flags.Path != "" {
				return handler.QRSave(qrcode, app.Flags.Path)
			}

			fmt.Fprint(os.Stdout, text)
			fmt.Fprint(os.Stdout, qrcode.String())

			return nil
		},
	}

	c.Flags().StringVarP(&app.Flags.Path, "output", "o", "",
		fmt.Sprintf("output image path (%s)", strings.Join(handler.QRFormats, ", ")))

	return c
}

func setupMenu(app *application.App, l *slog.Logger) *menu.Menu[*bookmark.Bookmark] {
	fm := app.Formatter()
	p := fm.Menu.Placeholder()

	kb := menucfg.NewBindBuilder().
		WithCommand(app.Command()).
		WithDBName(app.DBBaseName()).
		WithPlaceholder(p.Multi())

	k := app.Menu.Keymaps()

	return picker.NewWithFormatter(
		app, fm,
		menu.WithLogger(l),
		menu.WithMultiSelection(),
		menu.WithPreviewCmd(picker.PreviewCmd(app.Command(), app.DBBaseName(), "qr", p.Single())),
		menu.WithPreviewWindow("right,40%"),
		menu.WithKeybinds(
			kb.Builtin(k.ToggleAll, menu.KeybindActionToggleAll),
			kb.Builtin(k.Preview, menu.KeybindActionTogglePreview),
			kb.NewKeymap().WithBind(menu.KeyTab).WithDesc("toggle-select"),
		),
		// header
		menu.WithHeader("select record/s"),
		menu.WithHeaderLabel(" QR-code "),
		menu.WithHeaderKeymaps(),
	)
}
