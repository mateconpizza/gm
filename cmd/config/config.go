// Package config manages the application's configuration, including
// reading from and writing to configuration files (e.g., YAML), and
// providing helper functions for command-line configuration logic.
package config

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	files "github.com/mateconpizza/gofiles"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/bookmark/port"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/editor"
	"github.com/mateconpizza/gm/internal/ui"
	"github.com/mateconpizza/gm/internal/ui/printer"
)

func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "config",
		Aliases: []string{"cfg", "conf"},
		Short:   "configuration file",
		Annotations: command.ChainAnnotations(
			command.SkipFormatter,
			command.SkipDBCheck,
			command.SkipGitCheck,
		),
		Example: app.Example(`  $ {cmd} config create
  $ {cmd} config create --force
  $ {cmd} config edit
  $ {cmd} config view
  $ {cmd} config --print`),
		RunE: func(cmd *cobra.Command, args []string) error {
			if app.Flags.Print {
				return showPathFile(os.Stdout, app.Path.ConfigFile())
			}

			return cmd.Help()
		},
	}
	c.Flags().BoolVar(&app.Flags.Print, "print", false, "print config file location")
	command.HideFlag(c, "force", "reverse", "yes", "color", "db", "verbose")

	c.AddCommand(newCreateCmd(app), newEditCmd(app), newViewCmd(app))

	return c
}

func newCreateCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "create",
		Short: "create configuration file",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.Validate(); err != nil {
				return err
			}
			return createConfig(app, ui.NewDefaultConsole(app, app.Exit))
		},
	}
	command.HideFlag(c, "db", "reverse", "color", "yes")
	return c
}

func newEditCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:         "edit",
		Short:       "edit configuration file with text editor",
		Aliases:     []string{"e"},
		Annotations: command.SkipAppConfigValidation,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.Validate(); err != nil {
				return err
			}
			return editConfig(cmd.Context(), app)
		},
	}
	command.HideFlag(c, "color", "db", "force", "reverse", "yes")
	return c
}

func newViewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:     "view",
		Short:   "view current configuration",
		Aliases: []string{"v"},
		Example: app.Example(`  $ {cmd} config view
  $ {cmd} config view --format json
  $ {cmd} config view -f yaml`),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch app.Flags.Format {
			case "json":
				return cfgToJSON(app)
			case "yaml":
				return cfgToYAML(app)
			default:
				return printer.AppConfig(cmd.Context(), app, ui.NewDefaultConsole(app, app.Exit))
			}
		},
	}
	command.FlagsFormat(c, c.Flags(), app, "", command.OptionsOf("json", "yaml"))
	command.HideFlag(c, "reverse", "force", "yes", "db")
	return c
}

func cfgToJSON(app *application.App) error {
	app.DBName = strings.TrimSuffix(app.DBName, ".db")
	j, err := port.ToJSON(app)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, string(j))
	return nil
}

func cfgToYAML(app *application.App) error {
	app.DBName = strings.TrimSuffix(app.DBName, ".db")
	j, err := port.ToYAML(app)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, string(j))
	return nil
}

// createConfig dumps the app configuration to a YAML file.
func createConfig(app *application.App, c *ui.Console) error {
	cfgFile := app.Path.ConfigFile()
	if files.Exists(cfgFile) && !app.Flags.Force {
		p := c.Palette()
		f := p.BrightYellow.Wrap("--force", p.Italic, p.Bold)
		return fmt.Errorf("%w. use %s to overwrite", os.ErrExist, f)
	}

	if err := app.WriteConfig(app.Flags.Force); err != nil {
		return err
	}

	fmt.Fprintf(c.Writer(), "%s: file saved %q\n", app.Name, cfgFile)

	return nil
}

// editConfig edits the config file.
func editConfig(ctx context.Context, app *application.App) error {
	p := app.Path.ConfigFile()
	if !files.Exists(p) {
		return fmt.Errorf("config %w", os.ErrNotExist)
	}

	te, err := editor.NewEditor(app.Env.Editor, app.Logger())
	if err != nil {
		return err
	}

	return te.Open(ctx, p)
}

func showPathFile(w io.Writer, p string) error {
	if !files.Exists(p) {
		return fmt.Errorf("config %w", os.ErrNotExist)
	}

	fmt.Fprintln(w, p)

	return nil
}
