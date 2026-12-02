// Package cmd contains the core commands and initialization logic for the
// application.
package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/sys"
	"github.com/mateconpizza/gm/internal/ui/printer"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/git"
)

// NewRootCmd is the main command.
func NewRootCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:          app.Cmd + " [query]",
		Args:         cobra.MinimumNArgs(0),
		Short:        strings.ToLower(app.Info.Short),
		SilenceUsage: true,
		PersistentPreRunE: command.ChainHooks(
			command.HookEnsureAppInitialize(app),
			command.HookInjectApp(app),
			command.HookEnsureDatabase(app),
			command.HookAppCfgVal(app),
			command.HookFormatter(app),
			command.HookGitManager(app),
		),
		RunE: rootCmdFunc(app),
	}

	registerRootFlags(c, app)
	setupRootCmd(c)

	// initialize application state before command execution
	cobra.OnInitialize(func() {
		app.Initialize()

		// set up git env
		if app.Git.Enabled {
			remote, _ := git.Remote(c.Context(), app.Path.Git())
			app.Git.Remote = remote
		}
	})

	// register cleanup hooks to be executed on shutdown/exit
	registerCleanups(app)

	return c
}

// Execute executes the provided root command and exits on error.
func Execute(c *cobra.Command, err error) error {
	ctx, stop := sys.WithSignalContext(context.Background(), err)
	defer stop()

	return c.ExecuteContext(ctx)
}

func rootCmdFunc(app *application.App) command.HookE {
	return func(cmd *cobra.Command, args []string) error {
		if app.Flags.Version {
			fmt.Fprint(os.Stdout, app.PrettyVersion())
			return nil
		}

		return command.Execute(
			cmd.Context(),
			args,
			picker.NewMainMenu(app),
			func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
				c, f := d.Console(), app.Flags

				switch {
				case f.Field != "":
					return printer.ByField(ctx, c, f.Field, bs) // TODO: experimental
				case f.Preview != "":
					return printer.MenuPreview(c, bs, f.Preview)
				case f.Output == application.OutputFormat:
					return printer.Records(ctx, c, bs)
				default:
					return printer.Display(ctx, c, f.Output, bs)
				}
			},
		)
	}
}

func setupRootCmd(c *cobra.Command) {
	// add custom template function used inside usage/help templates
	cobra.AddTemplateFunc("hasFlags", command.TemplateHasFlags)
	cobra.AddTemplateFunc("flagUsages", command.TemplateFlagUsages)
	cobra.AddTemplateFunc("inheritedFlags", command.TemplateInheritedFlags)
	cobra.AddTemplateFunc("hasInheritedFlags", command.TemplateHasInheritedFlags)

	// override default usage template with a custom one
	c.SetUsageTemplate(command.UsageTemplate)

	// keep flag order as defined (do not sort alphabetically)
	c.PersistentFlags().SortFlags = false

	// hide the default completion command from help output
	c.CompletionOptions.HiddenDefaultCmd = true

	// suppress automatic error printing (handled manually elsewhere)
	c.SilenceErrors = true

	// disable command suggestions on invalid input
	c.DisableSuggestions = true

	// minimum edit distance for suggestions (irrelevant if disabled, but explicit)
	c.SuggestionsMinimumDistance = 1

	// remove the default help command from the command tree
	c.SetHelpCommand(&cobra.Command{Hidden: true})

	// preserve command registration order (no automatic sorting)
	cobra.EnableCommandSorting = false

	// ensure PersistentPreRun hooks are executed across command traversal
	cobra.EnableTraverseRunHooks = true
}
