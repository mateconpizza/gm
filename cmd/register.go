package cmd

import (
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/cmd/add"
	"github.com/mateconpizza/gm/cmd/config"
	"github.com/mateconpizza/gm/cmd/database"
	"github.com/mateconpizza/gm/cmd/edit"
	"github.com/mateconpizza/gm/cmd/gitcmd"
	"github.com/mateconpizza/gm/cmd/notes"
	"github.com/mateconpizza/gm/cmd/open"
	"github.com/mateconpizza/gm/cmd/qrcmd"
	"github.com/mateconpizza/gm/cmd/rm"
	"github.com/mateconpizza/gm/cmd/setup"
	tagcmd "github.com/mateconpizza/gm/cmd/tag"
	urlcmd "github.com/mateconpizza/gm/cmd/url"
	"github.com/mateconpizza/gm/cmd/yank"
	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/sys/cleanup"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/db"
)

// Setup registers all application commands with the CLI.
func Setup(root *cobra.Command, app *application.App) {
	cmds := []func(*application.App) *cobra.Command{
		add.NewCmd,
		edit.NewCmd,
		rm.NewCmd,
		open.NewCmd,
		yank.NewCmd,
		notes.NewCmd,
		qrcmd.NewCmd,
		urlcmd.NewCmd,
		tagcmd.NewCmd,
		database.NewCmd,
		gitcmd.NewCmd,
		config.NewCmd,
		setup.NewCmd,
	}

	for _, newCmd := range cmds {
		root.AddCommand(newCmd(app))
	}
	command.DisableFlagSorting(root)
}

func registerCleanups(_ *application.App) {
	// close all open connections
	cleanup.Register(func() error {
		db.Shutdown()
		return nil
	})
}

func registerRootFlags(c *cobra.Command, app *application.App) {
	// -- local --
	l := c.Flags()
	l.SortFlags = false

	// limit results (head/tail semantics)
	command.FlagQuery(c, l, app)

	// interactive mode
	command.FlagMenu(c, l, app)

	// output formatting
	command.FlagOutput(c, l, app, app.UI.Format(), command.OptionsOf(formatter.Formatters()...))

	// filtering strategy
	command.FlagFilter(c, l, app, command.NewOptions(bookmark.FilterAliases()))

	// sorting strategy (domain-specific ordering options)
	command.FlagSort(c, l, app, command.NewOptions(bookmark.SortAliases()))

	// field selection for output projection
	command.FlagFields(c, l, app, command.NewOptions(bookmark.FieldAliases()))

	// -- global --
	g := c.PersistentFlags()
	g.SortFlags = false

	// database selection
	command.FlagDatabase(c, g, app)

	// output colorization policy
	g.StringVar(&app.Flags.ColorStr, "color", "auto", "colorize output: auto, always, never")
	command.FlagCompletion(c, "color", command.OptionsOf(application.ColorOpt...))

	// non-interactive confirmation
	g.BoolVarP(&app.Flags.Yes, "yes", "y", false, "assume yes")

	// force execution even if safeguards would prevent it
	g.BoolVar(&app.Flags.Force, "force", false, "force action")

	// reverse results
	g.BoolVar(&app.Flags.Reverse, "reverse", false, "reverse sort order")

	// verbosity level
	g.CountVarP(&app.Flags.Verbose, "verbose", "v", "increase verbosity (-v, -vv, -vvv, -vvvv)")

	// version
	c.Flags().BoolVarP(&app.Flags.Version, "version", "V", false, "version")

	// hidden
	g.Bool("help", false, "")
	_ = g.MarkHidden("help")
	g.StringVar(&app.Flags.Preview, "preview", "", "")
	_ = g.MarkHidden("preview")
}
