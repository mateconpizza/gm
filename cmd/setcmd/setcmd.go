package setcmd

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/command"
	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/sys/terminal"
	"github.com/mateconpizza/gm/internal/ui"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/frame"
	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

type CmdFunc func(w io.Writer, app *application.App) *cobra.Command

func NewCmd(app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "set",
		Short: "application options",
	}

	registerSubCommands(c, app.Writer(), app, []CmdFunc{
		newFormatCmd,
		newGlyphsCmd,
		newBorderCmd,
		newMenuCmd,
	})
	return c
}

func newFormatCmd(w io.Writer, app *application.App) *cobra.Command {
	c := newSettingCmd(w, app, &Cfg{
		use:       "format",
		short:     "set format",
		configKey: "ui.format",
		options:   formatter.Formatters(),
		current:   func() string { return app.UI.FormatMode },
		validateAndSet: func(f string) error {
			if _, ok := formatter.Lookup(formatter.Format(f)); !ok {
				return application.ErrInvalidOption
			}
			app.UI.FormatMode = f
			return nil
		},
	})

	c.Flags().BoolVar(&app.Flags.Print, "print", false, "print options")
	command.FlagPager(c, c.Flags(), app)

	c.PreRunE = func(cmd *cobra.Command, args []string) error {
		if app.Flags.Print {
			return formatterDemo(cmd.Context(), app)
		}
		return nil
	}
	return c
}

func newGlyphsCmd(w io.Writer, app *application.App) *cobra.Command {
	return newSettingCmd(w, app, &Cfg{
		use:       "glyphs",
		short:     "set glyphs",
		configKey: "ui.glyphs",
		options:   formatter.ValidGlyphs(),
		current:   func() string { return app.UI.GlyphMode.String() },
		validateAndSet: func(g string) error {
			app.UI.GlyphMode = formatter.GlyphMode(g)
			return application.LoadGlyphs(app)
		},
	})
}

func newBorderCmd(w io.Writer, app *application.App) *cobra.Command {
	p := ansi.NewPalette(app.Flags.Color)

	c := newSettingCmd(w, app, &Cfg{
		use:       "border",
		short:     "set output borders",
		configKey: "ui.border",
		options:   frame.Borders(),
		current:   func() string { return app.UI.Border.Type.String() },
		validateAndSet: func(val string) error {
			app.UI.Border.Type = frame.Border(val)
			if _, ok := frame.Lookup(app.UI.Border.Type); !ok {
				return application.ErrInvalidOption
			}

			if _, ok := p.Lookup(app.Flags.ColorStr); app.Flags.ColorStr != "" && ok {
				app.UI.Border.Color = app.Flags.ColorStr
			}
			return nil
		},
	})

	c.Flags().BoolVar(&app.Flags.Print, "print", false, "print borders")
	command.FlagColor(c, c.Flags(), app)
	command.FlagPager(c, c.Flags(), app)

	c.PreRunE = func(cmd *cobra.Command, args []string) error {
		if !app.Flags.Print {
			return nil
		}

		t := terminal.New(terminal.WithPager(app.Flags.Pager != "never"))
		p := ansi.NewPalette(app.Flags.Color)

		frame.Demo(w,
			demoWidth(t),
			p.Bold.Format,
			p.Dim.Format,
		)

		return app.Failure()
	}

	return c
}

// demoWidth returns the usable width: the terminal width, capped at the
// terminal's maximum, with fallbacks for when it is unknown (piped output).
func demoWidth(t *terminal.Term) int {
	width := t.Width()
	if width <= 0 {
		width = t.MinWidth()
	}
	if width <= 0 {
		width = 80
	}
	if m := t.MaxWidth(); m > 0 {
		width = min(width, m)
	}
	return width
}

func formatterDemo(ctx context.Context, app *application.App) error {
	b := bookmark.New()
	b.ID = 42
	b.URL = "https://www.example.org/galaxy/42/earth"
	b.Title = "The Restaurant at the End of the Universe"
	b.Tags = "hitchhiker,magrathea,deep-thought"
	b.Desc = "A small blue-green planet orbiting an unremarkable star, " +
		"currently awaiting demolition by the Galactic Hyperspace Planning Council."
	b.Notes = "A small blue-green planet in a remote corner of the galaxy, " +
		"notable for its confusing geography, questionable life-forms, " +
		"and complete lack of decent interstellar transport.\n" +
		"Its inhabitants have recently been notified of an upcoming " +
		"demolition, though the notice was apparently filed in the " +
		"wrong sector and delivered several million years late.\n" +
		"Current status: mostly harmless. Avoid Vogon poetry.\n\n" +
		"```go\nfunc main() {\n    fmt.Println(\"Don't Panic!\")\n    answer := 42\n}\n```\n"

	b.Favorite = true
	b.IsActive = false
	b.HTTPStatusCode = 404
	b.Meta.Origin = "origin"
	b.Meta.Source = "profile-1"
	b.ArchiveTimestamp = "20060102150405"
	b.ArchiveURL = "https://web.archive.org/web/20260514100609/" + b.URL

	var sb strings.Builder
	p := app.Flags.Pager != "never"
	t := terminal.New(terminal.WithPager(p))
	formatter.Demo(&sb, ui.NewDefaultConsole(app, app.Exit), b, demoWidth(t))

	_ = t.Print(ctx, sb.String())

	return app.Failure()
}

type Cfg struct {
	use            string
	short          string
	configKey      string
	options        []string
	current        func() string
	validateAndSet func(val string) error
}

// newSettingCmd creates a subcommand for options validated against a static
// list or lookup function.
func newSettingCmd(w io.Writer, app *application.App, cfg *Cfg) *cobra.Command {
	return &cobra.Command{
		Use:               cfg.use,
		Short:             cfg.short,
		ValidArgsFunction: command.HookCompletion(command.OptionsOf(cfg.options...)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				fmt.Fprintln(w, "current:", cfg.current())
				fmt.Fprintf(w, "options: %s\n", command.WrapFields(cfg.options, ", ", terminal.MaxWidth()))
				return app.Failure()
			}

			v := args[0]
			if err := cfg.validateAndSet(v); err != nil {
				return command.InvalidErr(app.Name, cfg.configKey, v, cfg.options, application.ErrInvalidOption)
			}

			fmt.Fprintln(w, "current:", cfg.current())
			return app.WriteConfig(true)
		},
	}
}

func newMenuCmd(w io.Writer, app *application.App) *cobra.Command {
	c := &cobra.Command{
		Use:   "menu",
		Short: "set menu opts",
	}

	registerSubCommands(c, w, app, []CmdFunc{
		newMenuFormat,
		newMenuThemeCmd,
		newMenuPreviewCmd,
		newMenuHeaderCmd,
	})

	return c
}

func newMenuFormat(w io.Writer, app *application.App) *cobra.Command {
	c := newSettingCmd(w, app, &Cfg{
		use:       "format",
		short:     "set item formatter",
		configKey: "menu.format",
		options:   formatter.Formatters(),
		current:   func() string { return app.Menu.Format },
		validateAndSet: func(f string) error {
			if f == "default" {
				f = formatter.DefaultMenu.String()
			}
			if _, ok := formatter.Lookup(formatter.Format(f)); !ok {
				return application.ErrInvalidOption
			}
			app.Menu.Format = f
			return nil
		},
	})

	c.Flags().BoolVar(&app.Flags.Print, "print", false, "print options")
	command.FlagPager(c, c.Flags(), app)
	c.PreRunE = func(cmd *cobra.Command, args []string) error {
		if app.Flags.Print {
			return formatterDemo(cmd.Context(), app)
		}
		return nil
	}
	return c
}

func newMenuThemeCmd(w io.Writer, app *application.App) *cobra.Command {
	return newSettingCmd(w, app, &Cfg{
		use:       "layout",
		short:     "set menu layout",
		configKey: "menu.layout",
		options:   menucfg.Themes(),
		current:   func() string { return app.Menu.Theme.String() },
		validateAndSet: func(t string) error {
			if !slices.Contains(menucfg.Themes(), t) {
				return application.ErrInvalidOption
			}
			app.Menu.Theme = menucfg.Theme(t)
			return nil
		},
	})
}

func newMenuPreviewCmd(w io.Writer, app *application.App) *cobra.Command {
	opts := []string{"enable", "disable"}
	return newSettingCmd(w, app, &Cfg{
		use:       "preview",
		short:     "set preview status",
		configKey: "menu.preview",
		options:   []string{"enable", "disable"},
		current:   func() string { return boolFmtfunc(app.Menu.Preview) },
		validateAndSet: func(t string) error {
			if !slices.Contains(opts, t) {
				return application.ErrInvalidOption
			}
			app.Menu.Preview = t != "disable"
			return nil
		},
	})
}

func newMenuHeaderCmd(w io.Writer, app *application.App) *cobra.Command {
	opts := []string{"enable", "disable"}
	return newSettingCmd(w, app, &Cfg{
		use:       "header",
		short:     "set header status",
		configKey: "menu.header",
		options:   opts,
		current:   func() string { return boolFmtfunc(app.Menu.Header.Enabled) },
		validateAndSet: func(t string) error {
			if !slices.Contains(opts, t) {
				return application.ErrInvalidOption
			}
			app.Menu.Header.Enabled = t != "disable"
			return nil
		},
	})
}

// registerSubCommands adds subcommands to parent and hides common flags.
func registerSubCommands(parent *cobra.Command, w io.Writer, app *application.App, cmds []CmdFunc) {
	flags := []string{"yes", "force", "db", "color", "verbose"}
	for _, cmd := range cmds {
		cc := cmd(w, app)
		command.HideFlag(cc, flags...)
		parent.AddCommand(cc)
	}
	command.HideFlag(parent, flags...)
}

func boolFmtfunc(b bool) string {
	if b {
		return "enable"
	}
	return "disable"
}
