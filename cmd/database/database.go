// Package database handles bookmarks database management operations.
package database

import (
	"context"
	"fmt"
	"os"

	files "github.com/mateconpizza/gofiles"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/dbops"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/gitops"
	"github.com/mateconpizza/gm/internal/handler"
	"github.com/mateconpizza/gm/internal/ui"
	"github.com/mateconpizza/gm/internal/ui/printer"
	"github.com/mateconpizza/gm/pkg/db"
)

// NewCmd database management.
func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "db",
		Aliases: []string{"database", "d", "repo"},
		Short:   "database operations",
	}

	c.AddCommand(
		newUseCmd(app),          // switch context
		newCurrentCmd(app),      // inspect current
		newListCmd(app),         // inspect all
		newDatabaseLoadCmd(app), // select database to load
		newStatsCmd(app),        // inspect one
		newBackupCmd(app),       // safe management
		newDropCmd(app),         // most destructive
		newLockCmd(app),         // restrict access
		newUnlockCmd(app),       // restore access
		newImportCmd(app),       // data in
		newExportCmd(app),       // data out
		newReorderCmd(app),      // reorder IDs
		newVacuumCmd(app),       // compact database file
		newRenameCmd(app),       // rename database
	)
	command.HideFlag(c, "color", "db", "force", "reverse", "verbose", "yes")
	return c
}

func newStatsCmd(app *application.App) *cobra.Command {
	// FIX: use `format` flag (json, yaml)
	c := &cobra.Command{
		Use:         "stats",
		Short:       "show database stats",
		Aliases:     []string{"i", "show", "info", "status"},
		Annotations: command.SkipGitSync,
		Example: app.Example(`  $ {cmd} db stats
  $ {cmd} db stats --db work
  $ {cmd} db stats --json
  $ {cmd} db stats --db {db} --json`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, func(ctx context.Context, d *deps.Deps) error {
				return printer.RepoStats(ctx, d, gitops.Info)
			})
		},
	}
	command.FlagsFormat(c, c.Flags(), app, "", command.OptionsOf("json"))
	command.FlagCompletion(c, "format", command.OptionsOf("json"))
	command.HideFlag(c, "force", "reverse", "yes")
	return c
}

func newListCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:         "list",
		Aliases:     []string{"l", "ls"},
		Short:       "list all databases",
		Annotations: command.SkipGitSync,
		Example:     app.Example(`  $ {cmd} db list`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return printer.DatabasesTable(cmd.Context(), os.Stdout, app.Path.Home(),
				printer.WithDecorator(printer.DatabaseDecorator(app)),
				printer.WithPreprocessor(func(paths []string) []string {
					files.PrioritizeFile(paths, app.DBName)
					return paths
				}),
			)
		},
	}
	command.HideFlag(c, "force", "yes", "reverse", "db")
	return c
}

func newDatabaseLoadCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "select",
		Aliases: []string{"sel"},
		Hidden:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return dbops.LoadFromMenu(cmd.Context(), app)
		},
	}
	command.HideFlag(c, "db", "force", "reverse", "yes")
	return c
}

func newDropCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "drop",
		Short: "drop a database",
		Example: app.Example(`  $ {cmd} db drop --db {db}
  $ {cmd} db drop --db {db} --yes
  $ {cmd} db drop --db work --yes`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, handler.DropRepo)
		},
	}
	command.FlagDBRequired(c, app)
	command.HideFlag(c, "reverse")
	return c
}

func newLockCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:         "lock",
		Short:       "lock a database",
		Annotations: command.SkipGitSync,
		Example: app.Example(`  $ {cmd} db lock --db {db}
  $ {cmd} db lock --db work`),
		RunE: func(cmd *cobra.Command, args []string) error {
			return dbops.LockDatabase(cmd.Context(), app, ui.NewDefaultConsole(app, app.Exit), args)
		},
	}
	command.HideFlag(c, "reverse")
	return c
}

func newUnlockCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "unlock",
		Short: "unlock a database",
		Example: app.Example(`  $ {cmd} db unlock --db {db}
  $ {cmd} db unlock --db work`),
		Annotations: command.ChainAnnotations(
			command.SkipDBCheck,
			command.SkipGitSync,
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			return dbops.UnlockDatabase(cmd.Context(), app, ui.NewDefaultConsole(app, app.Exit), args)
		},
	}
	command.HideFlag(c, "reverse")
	return c
}

func newUseCmd(app *application.App) *cobra.Command {
	opts := command.OptionsOf(append(dbops.DatabasesNames(app), "default")...)

	c := &cobra.Command{
		Use:   "use [name]",
		Short: "set default database",
		Annotations: command.ChainAnnotations(
			command.SkipDBCheck,
			command.SkipGitSync,
		),
		ValidArgsFunction: command.HookCompletion(opts),
		Example: app.Example(`  $ {cmd} db use <name>
  $ {cmd} db use default`),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			return dbops.SetDefault(cmd.Context(), app, args[0])
		},
	}
	command.HideFlag(c, "color", "db", "force", "reverse", "yes")
	return c
}

func newCurrentCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "current",
		Short:   "current default",
		Aliases: []string{"default", "def"},
		Annotations: command.ChainAnnotations(
			command.SkipDBCheck,
			command.SkipGitSync,
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintln(os.Stdout, files.StripExts(app.DBName))
			return nil
		},
	}
	command.HideFlag(c, "color", "db", "force", "reverse", "yes")
	return c
}

func newReorderCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "reorder",
		Short: "renumber bookmark IDs sequentially",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := db.New(cmd.Context(), app.Path.DB())
			if err != nil {
				return err
			}
			defer r.Close()
			return dbops.ReorderDatabase(cmd.Context(), app, r, ui.NewDefaultConsole(app, app.Exit))
		},
	}
	command.HideFlag(c, "reverse")
	return c
}

func newVacuumCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "vacuum",
		Short: "compact and rebuild the database file",
		RunE: func(cmd *cobra.Command, args []string) error {
			return dbops.VacuumDatabase(cmd.Context(), app)
		},
	}
	command.HideFlag(c, "color", "reverse", "force", "yes")
	return c
}

func newRenameCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "rename",
		Short:   "rename database",
		Aliases: []string{"mv", "move"},
		Example: app.Example(`  $ {cmd} db mv --db other --to work
  $ {cmd} db rename --db other --to work`),
		PreRunE: command.HookValidateRenameTarget(app),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, func(ctx context.Context, d *deps.Deps) error {
				return handler.Rename(ctx, d, files.EnsureExt(app.Flags.Rename, ".db"), os.Rename)
			})
		},
	}
	command.FlagDBRequired(c, app)
	c.Flags().StringVar(&app.Flags.Rename, "to", "", "new name")
	_ = c.MarkFlagRequired("name")
	command.HideFlag(c, "reverse")
	return c
}
