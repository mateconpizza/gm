package command

import (
	"path/filepath"
	"strings"

	files "github.com/mateconpizza/gofiles"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/db"
)

const UsageTemplate = `usage: {{if .Runnable}}{{.UseLine}}{{end}}{{if .HasAvailableSubCommands}} [command]{{end}}
{{- if gt (len .Aliases) 0}}

aliases: {{.NameAndAliases}}
{{- end}}
{{- if .HasExample}}

examples:
{{.Example}}
{{- end}}
{{- if gt (len .Commands) 0}}

commands:
{{- range .Commands}}
  {{- if or .IsAvailableCommand (eq .Name "help")}}
  {{rpad .Name .NamePadding}} {{.Short}}
  {{- end}}
{{- end}}
{{- end}}
{{- if hasFlags .}}

flags:
{{flagUsages .LocalFlags | trimTrailingWhitespaces}}
{{- end}}
{{- if .HasAvailableInheritedFlags}}

global:
{{flagUsages .InheritedFlags | trimTrailingWhitespaces}}
{{- end}}
`

func FlagOutput(c *cobra.Command, app *application.App, def string, supported []string) {
	c.Flags().StringVarP(&app.Flags.Output, "output", "o", def, wrapAtWidth(supported, 60))
	FlagCompletion(c, "output", func(cmd *cobra.Command) ([]string, error) {
		return supported, nil
	})
	PrependHookE(c, HookFlagValidation("output", supported))
}

func FlagFields(c *cobra.Command, app *application.App, supported []string) {
	c.Flags().StringVarP(&app.Flags.Field, "fields", "f", "", wrapAtWidth(supported, 60))
	FlagCompletion(c, "fields", func(cmd *cobra.Command) ([]string, error) {
		return supported, nil
	})
	PrependHookE(c, HookFlagValidation("fields", supported))
}

func FlagDBRequired(c *cobra.Command, app *application.App) {
	c.Flags().StringVar(&app.DBName, "db", app.DBName, "database name")
	_ = c.MarkFlagRequired("db")
}

func FlagDatabase(c *cobra.Command, app *application.App) {
	g := c.PersistentFlags()
	g.StringVar(&app.DBName, "db", app.DBName, "database name")

	items, _ := files.FindByExtension(app.Path.Home(), ".db")
	dbs := make([]string, 0, len(items))
	for _, f := range items {
		base := filepath.Base(f)
		dbs = append(dbs, strings.TrimSuffix(base, ".db"))
	}

	FlagCompletion(c, "db", func(cmd *cobra.Command) ([]string, error) {
		return dbs, nil
	})
}

func FlagsFilter(c *cobra.Command, app *application.App) {
	c.Flags().StringSliceVarP(&app.Flags.Tags, "tag", "t", nil, "filter by tag(s)")
	c.Flags().IntVarP(&app.Flags.Head, "head", "H", 0, "limit to first N bookmarks")
	c.Flags().IntVarP(&app.Flags.Tail, "tail", "T", 0, "limit to last N bookmarks")
	FlagCompletion(c, "tag", tagFetcher(app))
}

func FlagsFormat(c *cobra.Command, app *application.App, supported []string) {
	c.Flags().StringVarP(&app.Flags.Format, "format", "f", "bookmark", wrapAtWidth(supported, 60))
	FlagCompletion(c, "format", func(cmd *cobra.Command) ([]string, error) {
		return supported, nil
	})
	PrependHookE(c, HookFlagValidation("format", supported))
}

func FlagMenu(c *cobra.Command, app *application.App) {
	c.Flags().BoolVarP(&app.Flags.Menu, "menu", "m", false, "select interactively")
}

func FlagSort(c *cobra.Command, app *application.App, supported []string) {
	c.Flags().StringVarP(&app.Flags.Sort, "sort", "s", "", wrapAtWidth(supported, 70))
	FlagCompletion(c, "sort", func(cmd *cobra.Command) ([]string, error) {
		return supported, nil
	})
}

func FlagFilter(c *cobra.Command, app *application.App, supported []string) {
	c.PersistentFlags().StringVarP(&app.Flags.Filter, "filter", "F", "", wrapAtWidth(supported, 120))
	FlagCompletion(c, "filter", func(cmd *cobra.Command) ([]string, error) {
		return supported, nil
	})
	PrependHookE(c, HookFlagValidation("filter", supported))
}

func TemplateHasFlags(c *cobra.Command) bool {
	hasVisible := false
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if !f.Hidden {
			hasVisible = true
		}
	})
	return hasVisible
}

const (
	boolHint = "[=true|false]"
	flagGap  = 4
)

// TemplateFlagUsages is fs.TemplateFlagUsages() without the bool hint, re-aligned.
func TemplateFlagUsages(fs *pflag.FlagSet) string {
	// FIX: https://github.com/spf13/pflag/issues/454
	lines := strings.Split(
		strings.ReplaceAll(fs.FlagUsages(), boolHint, ""),
		"\n",
	)

	var oldCol, newCol int

	// find the original and adjusted description columns.
	for _, line := range lines {
		end, start, ok := splitFlagLine(line)
		if !ok {
			continue
		}

		oldCol = start
		newCol = max(newCol, end+flagGap)
	}

	// re-align descriptions and wrapped lines.
	for i, line := range lines {
		end, start, ok := splitFlagLine(line)
		switch {
		case ok:
			lines[i] = line[:end] +
				strings.Repeat(" ", newCol-end) +
				line[start:]

		case strings.TrimSpace(line) != "" &&
			len(line)-len(strings.TrimLeft(line, " ")) == oldCol:
			lines[i] = strings.Repeat(" ", newCol) + strings.TrimLeft(line, " ")
		}
	}

	return strings.Join(lines, "\n")
}

func HideFlag(c *cobra.Command, names ...string) {
	for _, name := range names {
		// search local flags
		if f := c.Flags().Lookup(name); f != nil {
			f.Hidden = true
			continue
		}
		// search in flags inherited from the parent
		if f := c.InheritedFlags().Lookup(name); f != nil {
			f.Hidden = true
			continue
		}
		// not found?: register as local and hide
		c.Flags().Bool(name, false, "")
		_ = c.Flags().MarkHidden(name)
	}
}

// DisableFlagSorting recursively disables flag sorting on a command
// and all its subcommands.
func DisableFlagSorting(c *cobra.Command) *cobra.Command {
	c.Flags().SortFlags = false
	c.InheritedFlags().SortFlags = false
	c.PersistentFlags().SortFlags = false
	for _, sub := range c.Commands() {
		DisableFlagSorting(sub)
	}
	return c
}

type FlagItemsFetcher func(cmd *cobra.Command) ([]string, error)

func FlagCompletion(c *cobra.Command, flag string, fetch FlagItemsFetcher) {
	_ = c.RegisterFlagCompletionFunc(
		flag,
		func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			items, err := fetch(cmd)
			if err != nil {
				return nil, cobra.ShellCompDirectiveError
			}
			return items, cobra.ShellCompDirectiveNoFileComp
		},
	)
}

func tagFetcher(app *application.App) FlagItemsFetcher {
	return func(cmd *cobra.Command) ([]string, error) {
		dbName := app.DBName

		if cmd.Flags().Changed("db") {
			if v, err := cmd.Flags().GetString("db"); err == nil {
				dbName = v
			}
		}

		dbPath := filepath.Join(app.Path.Data, files.EnsureExt(dbName, ".db"))
		if !files.Exists(dbPath) {
			return nil, nil
		}

		r, err := db.New(cmd.Context(), dbPath)
		if err != nil {
			return nil, err
		}
		defer r.Close()

		tags, err := db.TagsList(cmd.Context(), r)
		if err != nil {
			return nil, err
		}

		return tags, nil
	}
}

func wrapAtWidth(supported []string, w int) string { return WrapFields(supported, ", ", w) }

// WrapFields formats fields into lines no longer than maxLen,
// joining fields with sep and inserting newlines when needed.
func WrapFields(fields []string, sep string, maxLen int) string {
	var sb strings.Builder
	line := ""

	for i, f := range fields {
		part := f
		if i < len(fields)-1 {
			part += sep
		}

		if txt.VisibleWidth(line)+txt.VisibleWidth(part) > maxLen && line != "" {
			sb.WriteString(line)
			sb.WriteByte('\n')
			line = part
		} else {
			line += part
		}
	}

	sb.WriteString(line)
	return sb.String()
}

// splitFlagLine finds, in a pflag help line, where the flag part ends and
// where the description starts. pflag separates them with at least 3 spaces.
func splitFlagLine(l string) (end, start int, ok bool) {
	trimmed := strings.TrimLeft(l, " ")
	lead := len(l) - len(trimmed)
	if lead > 6 || !strings.HasPrefix(trimmed, "-") {
		return 0, 0, false
	}

	i := strings.Index(trimmed, "   ")
	if i < 0 {
		return 0, 0, false
	}

	end = lead + i
	start = len(l) - len(strings.TrimLeft(l[end:], " "))

	return end, start, true
}
