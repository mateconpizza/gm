package command

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	files "github.com/mateconpizza/gofiles"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/bookmark"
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
{{- if hasInheritedFlags .}}

global:
{{flagUsages (inheritedFlags .) | trimTrailingWhitespaces}}
{{- end}}
`

func FlagOutput(c *cobra.Command, f *pflag.FlagSet, app *application.App, def string, opts Options) {
	f.StringVarP(&app.Flags.Output, "output", "o", def, WrapAtWidth(opts.Names(), 60))
	FlagCompletion(c, "output", opts)
	PrependHookE(c, HookFlagValidation("output", opts.Names()))
}

func FlagFields(c *cobra.Command, f *pflag.FlagSet, app *application.App, opts Options) {
	f.StringVarP(&app.Flags.Field, "fields", "f", "", WrapAtWidth(opts.Names(), 60))
	FlagListCompletion(c, "fields", opts)
	PrependHookE(c, HookOptValidation("fields", opts))
}

func FlagDBRequired(c *cobra.Command, app *application.App) {
	c.Flags().StringVar(&app.DBName, "db", app.DBName, "database name")
	_ = c.MarkFlagRequired("db")
}

func FlagDatabase(c *cobra.Command, f *pflag.FlagSet, app *application.App) {
	f.StringVar(&app.DBName, "db", app.DBName, "database name")

	items, err := files.FindByExtension(app.Path.Home(), ".db")
	if err != nil {
		app.Logger().With("stage", "flag-database").
			Warn("init", "error", err)
		return
	}
	dbs := make([]string, 0, len(items))
	for _, f := range items {
		base := filepath.Base(f)
		dbs = append(dbs, strings.TrimSuffix(base, ".db"))
	}
	FlagCompletion(c, "db", OptionsOf(dbs...))
}

func FlagQuery(c *cobra.Command, f *pflag.FlagSet, app *application.App) {
	f.SortFlags = false
	f.StringSliceVarP(&app.Flags.Tags, "tag", "t", nil, "filter by tag(s)")
	f.IntVarP(&app.Flags.Head, "head", "H", 0, "limit to first N bookmarks")
	f.IntVarP(&app.Flags.Tail, "tail", "T", 0, "limit to last N bookmarks")
	FlagCompletionFunc(c, "tag", tagFetcher(app))
}

func FlagsFormat(c *cobra.Command, f *pflag.FlagSet, app *application.App, def string, opts Options) {
	f.SortFlags = false
	f.StringVarP(&app.Flags.Format, "format", "f", def, WrapAtWidth(opts.Names(), 60))
	FlagCompletion(c, "format", opts)
	PrependHookE(c, HookOptValidation("format", opts))
}

func FlagMenu(c *cobra.Command, f *pflag.FlagSet, app *application.App) {
	f.SortFlags = false
	f.BoolVarP(&app.Flags.Menu, "menu", "m", false, "select interactively")
}

func FlagSort(c *cobra.Command, f *pflag.FlagSet, app *application.App, opts Options) {
	f.SortFlags = false
	f.StringVarP(&app.Flags.Sort, "sort", "s", "", WrapAtWidth(opts.Names(), 60))
	FlagCompletion(c, "sort", opts)
	PrependHookE(c, HookOptValidation("sort", opts))
}

func FlagFilter(c *cobra.Command, f *pflag.FlagSet, app *application.App, opts Options) {
	f.SortFlags = false
	f.StringVarP(&app.Flags.Filter, "filter", "F", "", WrapAtWidth(opts.Names(), 120))
	FlagCompletion(c, "filter", opts)
	PrependHookE(c, HookOptValidation("filter", opts))
}

func FlagPager(c *cobra.Command, f *pflag.FlagSet, app *application.App) {
	registerModeFlag(c, f, "pager", &app.Flags.Pager, "display with pager")
}

func FlagColor(c *cobra.Command, f *pflag.FlagSet, app *application.App) {
	registerModeFlag(c, f, "color", &app.Flags.ColorStr, "colorize output")
}

func registerModeFlag(c *cobra.Command, f *pflag.FlagSet, name string, dst *string, usage string) {
	f.SortFlags = false
	opts := OptionsOf(application.ModeOptions...)

	f.StringVar(dst, name, "auto", usage+": "+strings.Join(opts.Names(), ", "))
	FlagCompletion(c, name, opts)
	PrependHookE(c, HookOptValidation(name, opts))
}

func CommonFlags(c *cobra.Command, f *pflag.FlagSet, app *application.App) {
	FlagMenu(c, f, app)
	FlagOutput(c, f, app, app.UI.Format(), OptionsOf(formatter.Formatters()...))
	FlagQuery(c, f, app)
	FlagSort(c, f, app, NewOptions(bookmark.SortAliases()))
	FlagFilter(c, f, app, NewOptions(bookmark.FilterAliases()))
	f.BoolVar(&app.Flags.Reverse, "reverse", false, "reverse sort order")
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

// TemplateInheritedFlags returns c's inherited flags minus the ones hidden for c.
func TemplateInheritedFlags(c *cobra.Command) *pflag.FlagSet {
	hidden := strings.Split(c.Annotations[AnnotationHideFlags], ",")

	out := pflag.NewFlagSet(c.Name(), pflag.ContinueOnError)
	c.InheritedFlags().VisitAll(func(f *pflag.Flag) {
		if !slices.Contains(hidden, f.Name) {
			out.AddFlag(f) // read-only use: only rendered, never parsed
		}
	})

	return out
}

func TemplateHasInheritedFlags(c *cobra.Command) bool {
	return TemplateInheritedFlags(c).HasAvailableFlags()
}

// HideFlag leaves inherited flags out of c's help. They remain defined, so
// scripts that pass them keep working.
func HideFlag(c *cobra.Command, names ...string) {
	// Annotations can be a shared map.
	c.Annotations = maps.Clone(c.Annotations)
	if c.Annotations == nil {
		c.Annotations = map[string]string{}
	}

	prev := c.Annotations[AnnotationHideFlags]
	c.Annotations[AnnotationHideFlags] = strings.Trim(prev+","+strings.Join(names, ","), ",")
}

// FlagItemsFetcher returns completion candidates computed at completion time.
type FlagItemsFetcher func(cmd *cobra.Command) ([]string, error)

// FlagCompletion registers completion for a single-value flag from opts.
// Only canonical names are offered, so aliases don't clutter the list.
func FlagCompletion(c *cobra.Command, flag string, opts Options) {
	_ = c.RegisterFlagCompletionFunc(
		flag,
		func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return filterPrefix(opts.Names(), toComplete), cobra.ShellCompDirectiveNoFileComp
		},
	)
}

// FlagCompletionFunc registers completion for a flag whose candidates are
// computed when the user presses TAB.
func FlagCompletionFunc(c *cobra.Command, flag string, fetch FlagItemsFetcher) {
	_ = c.RegisterFlagCompletionFunc(
		flag,
		func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			items, err := fetch(cmd)
			if err != nil {
				return nil, cobra.ShellCompDirectiveError
			}
			return filterPrefix(items, toComplete), cobra.ShellCompDirectiveNoFileComp
		},
	)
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

// filterPrefix returns the items that start with prefix.
func filterPrefix(items []string, prefix string) []string {
	if prefix == "" {
		return items
	}

	out := make([]string, 0, len(items))
	for _, it := range items {
		if strings.HasPrefix(it, prefix) {
			out = append(out, it)
		}
	}

	return out
}

// FlagListCompletion completes a comma-separated flag value ("url,tit<TAB>"):
// it keeps what was already typed and offers the options not used yet.
func FlagListCompletion(c *cobra.Command, flag string, opts Options) {
	_ = c.RegisterFlagCompletionFunc(
		flag,
		func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			// "url,ti" -> prefix "url,", partial "ti"
			var prefix string
			if i := strings.LastIndex(toComplete, ","); i >= 0 {
				prefix = toComplete[:i+1]
			}
			partial := toComplete[len(prefix):]

			// Values already typed, resolved to canonical names so that an
			// alias ("fav") also hides its option ("favorite").
			used := make(map[string]bool)
			for v := range strings.SplitSeq(strings.TrimSuffix(prefix, ","), ",") {
				if v = strings.TrimSpace(v); v == "" {
					continue
				}
				if canonical, ok := opts.Resolve(v); ok {
					v = canonical
				}
				used[v] = true
			}

			var out []string
			for _, name := range opts.Names() {
				if !used[name] && strings.HasPrefix(name, partial) {
					out = append(out, prefix+name)
				}
			}

			// NoSpace: after "url" the shell must not insert a space, so you can
			// type "," and complete again.
			return out, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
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

func WrapAtWidth(supported []string, w int) string { return WrapFields(supported, ", ", w) }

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
