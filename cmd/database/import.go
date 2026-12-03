package database

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/cmd/gitcmd"
	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/bookmark/port"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/sys/browser/blink"
	"github.com/mateconpizza/gm/internal/sys/browser/gecko"
)

func newImportCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:                "import",
		Aliases:            []string{"imp", "i"},
		Short:              "import bookmarks",
		PersistentPostRunE: command.HookGitSync(app),
	}
	c.AddCommand(
		newImportHTMLCmd(app),
		newImportBrowserCmd(app),
		newImportFromDatabaseCmd(app),
		newImportFromBackupCmd(app),
		newImportFromGit(app),
		newImportFromJSON(app),
		newImportFromCSV(app),
	)
	command.HideFlag(c, "color", "db", "force", "reverse", "verbose", "yes")
	return c
}

func newImportFromDatabaseCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "database",
		Short:   "import from database",
		Aliases: []string{"db"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if app.Flags.Path != "" {
				return newImportFromFileCmd(app).RunE(cmd, args)
			}
			return command.Run(cmd.Context(), args, port.ImportFromDatabase)
		},
	}

	c.Flags().StringVarP(&app.Flags.Path, "filename", "f", "", "database path")

	return c
}

func newImportFromBackupCmd(_ *application.App) *cobra.Command {
	return &cobra.Command{
		Use:     "backup",
		Short:   "import from backup",
		Aliases: []string{"bk"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, port.ImportFromBackup)
		},
	}
}

func newImportBrowserCmd(app *application.App) *cobra.Command {
	var f port.FlagsBrowserImport

	opts := command.OptionsOf(gecko.Engine, blink.Engine)

	c := &cobra.Command{
		Use:     "browser",
		Short:   "import from browser",
		PreRunE: command.HookOptValidation("type", opts),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.Args = args
			app.SetLogger(app.Logger().With("cmd", command.Slug(cmd)))
			return command.Run(cmd.Context(), args, port.ImportFromBrowser(&f))
		},
	}

	c.Flags().StringVarP(&f.Path, "path", "p", "", "browser path")
	c.Flags().StringVarP(&f.Type, "type", "t", "", "browser type")
	command.FlagCompletionNew(c, "type", opts)
	c.MarkFlagsRequiredTogether("path", "type")

	return c
}

func newImportHTMLCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "html",
		Short: "import from html",
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, func(ctx context.Context, d *deps.Deps) error {
				return port.ImportFromHTML(cmd.Context(), d, app.Flags.Path)
			})
		},
	}

	c.Flags().StringVarP(&app.Flags.Path, "filename", "f", "", "filename path")
	_ = c.MarkFlagRequired("filename")

	return c
}

func newImportFromFileCmd(app *application.App) *cobra.Command {
	return &cobra.Command{
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, func(ctx context.Context, d *deps.Deps) error {
				return port.ImportFromDatabasePath(cmd.Context(), d, app.Flags.Path)
			})
		},
	}
}

func newImportFromGit(app *application.App) *cobra.Command {
	var c *cobra.Command

	g := gitcmd.NewCmd(app)
	for _, cmd := range g.Commands() {
		if cmd.Name() == "clone" {
			c = &cobra.Command{
				Use:   "git",
				Short: "import from git",
				Args:  cobra.MinimumNArgs(1),
				RunE:  cmd.RunE,
			}
		}
	}

	return c
}

func newImportFromJSON(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "json",
		Short: "import from json",
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, func(ctx context.Context, d *deps.Deps) error {
				return port.ImportFromJSON(cmd.Context(), d, app.Flags.Path)
			})
		},
	}

	c.Flags().StringVarP(&app.Flags.Path, "filename", "f", "", "filename path")
	_ = c.MarkFlagRequired("filename")

	return c
}

func newImportFromCSV(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "csv",
		Short: "import from csv",
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.Run(cmd.Context(), args, func(ctx context.Context, d *deps.Deps) error {
				return port.ImportFromCSV(cmd.Context(), d, app.Flags.Path)
			})
		},
	}
	c.Flags().StringVarP(&app.Flags.Path, "filename", "f", "", "filename path")
	_ = c.MarkFlagRequired("filename")
	return c
}
