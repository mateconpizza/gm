package command

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	files "github.com/mateconpizza/gofiles"
	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/dbops"
	"github.com/mateconpizza/gm/internal/gitops"
	"github.com/mateconpizza/gm/internal/locker"
	"github.com/mateconpizza/gm/internal/sys/terminal"
	"github.com/mateconpizza/gm/internal/ui"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/frame"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/db"
	"github.com/mateconpizza/gm/pkg/git"
)

var (
	ErrInvalidOption = errors.New("invalid option")
	ErrDBUnlockFirst = errors.New("unlock database first")
)

const (
	AnnotationSkipDBCheck   = "skip-db-check"
	AnnotationSkipFormatter = "skip-formatter"
	AnnotationSkipGitCheck  = "skip-git-check"
	AnnotationSkipGitSync   = "skip-git-sync"
	AnnotationSkipGitReadme = "skip-git-readme"
	AnnotationSkipAppCfg    = "skip-app-cfg-validation"
	AnnotationHideFlags     = "hide-flags"
)

var (
	// SkipDBCheck skips the database existence check.
	SkipDBCheck = map[string]string{AnnotationSkipDBCheck: "true"}

	// SkipGitSync skips the git commit.
	SkipGitSync = map[string]string{AnnotationSkipGitSync: "true"}

	// SkipGitCheck skips the git existence check.
	SkipGitCheck = map[string]string{AnnotationSkipGitCheck: "true"}

	// SkipGitReadmeCheck skips the git README check.
	SkipGitReadmeCheck = map[string]string{AnnotationSkipGitReadme: "true"}

	// SkipFormatter skips output format validation.
	SkipFormatter = map[string]string{AnnotationSkipFormatter: "true"}

	// SkipAppConfigValidation skips application config validation.
	SkipAppConfigValidation = map[string]string{AnnotationSkipAppCfg: "true"}

	// databaseChecked tracks whether the database check has run.
	databaseChecked bool
)

// ChainAnnotations merges multiple annotation maps into one.
func ChainAnnotations(annotations ...map[string]string) map[string]string {
	m := make(map[string]string)
	for _, ann := range annotations {
		maps.Copy(m, ann)
	}
	return m
}

// HookE is the function signature used for Cobra PersistentPreRunE hooks.
// It takes the current command and its arguments, and returns an error
// if the pre-run checks fail.
type HookE func(cmd *cobra.Command, args []string) error

type Hook func(cmd *cobra.Command, args []string)

// ChainHooks chains multiple Hook functions into a single PersistentPreRunE.
// Hooks run in the order provided. The first non-nil error stops execution.
func ChainHooks(hooks ...HookE) HookE {
	return func(cmd *cobra.Command, args []string) error {
		for _, h := range hooks {
			if h == nil {
				continue
			}
			if err := h(cmd, args); err != nil {
				return err
			}
		}
		return nil
	}
}

// PrependHookE adds hooks before the command's existing PreRunE.
func PrependHookE(c *cobra.Command, hooks ...HookE) {
	hooks = append(hooks, HookE(c.PreRunE))
	c.PreRunE = ChainHooks(hooks...)
}

// AppendHookE adds hooks after the command's existing PreRunE.
func AppendHookE(c *cobra.Command, hooks ...HookE) {
	hooks = append([]HookE{HookE(c.PreRunE)}, hooks...)
	c.PreRunE = ChainHooks(hooks...)
}

// HookEnsureDatabase ensures the database exists before command execution.
// Skips check for unlock operations and commands annotated with "skip-db-check".
// Returns an error if database is missing, locked, or needs initialization.
func HookEnsureDatabase(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "ensure-db", "cmd", Slug(cmd))

		if cmd.HasParent() {
			log = log.With("parent", cmd.Parent().Name())
		}

		if exit := dispatch(cmd, app); exit {
			return nil
		}

		if skippedBy := cmdWithAnnotation(cmd, AnnotationSkipDBCheck); skippedBy != nil {
			log.Debug("skipping db check", "skipped_by", Slug(skippedBy))
			return nil
		}

		if app.DBBaseName() == "" {
			return fmt.Errorf("%w: %q", application.ErrDatabaseInvalidName, app.DBName)
		}

		// If check already passed, return early
		if databaseChecked {
			return nil
		}

		path := app.Path.DB()
		if files.Exists(path) {
			log.Info("database found", "path", path)
			databaseChecked = true
			return nil
		}

		if err := checkDatabaseLocked(path); err != nil {
			log.Error("database locked", "path", path)
			return err
		}

		p := ansi.NewPalette(app.Flags.Color)
		i := p.BrightYellow.With(p.Italic).Sprintf("%s init", app.Cmd)
		return fmt.Errorf("%w %q: use '%s' to initialize", db.ErrDBNotFound, strings.TrimSuffix(app.DBName, ".db"), i)
	}
}

// HookCheckIfDatabaseInitialized checks if database file exists and is initialized.
// Returns error if database already exists to prevent accidental re-initialization.
func HookCheckIfDatabaseInitialized(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	if err := ctx.Err(); err != nil {
		return err
	}

	app, err := application.FromContext(ctx)
	if err != nil {
		return fmt.Errorf("failed to get config: %w", err)
	}

	if files.Exists(app.Path.DB()) {
		if ok, _ := dbops.IsInitializedFromPath(ctx, app.Path.DB()); ok {
			return fmt.Errorf("%w: %q", db.ErrDBAlreadyInitialized, app.DBName)
		}
		return fmt.Errorf("%q %w", app.DBName, db.ErrDBAlreadyInitialized)
	}

	return nil
}

// HookGitEnsureEnv ensures Git environment is properly set up.
func HookGitEnsureEnv(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "git-ensure-env", "cmd", Slug(cmd))

		if hasHelpArg(args) {
			_ = cmd.Help()
			return app.Failure()
		}

		if skippedBy := cmdWithAnnotation(cmd, AnnotationSkipGitCheck); skippedBy != nil {
			log.Debug("skipping git environment check", "skipped_by", Slug(skippedBy))
			return nil
		}

		log.Debug("checking git environment")

		_, err := git.New(app.Path.Git())
		if err != nil {
			return fmt.Errorf("hook git: %w", err)
		}

		if cmd.Name() == "init" {
			log.Debug("git setup command, skipping initialization check")
			return nil
		}

		isInitialized := git.Initialized(app.Path.Git())
		if !app.GitEnabled() && isInitialized {
			log.Debug("git is disabled but repository is initialized")
			return git.ErrGitDisabled
		}

		if !isInitialized {
			log.Debug("git repository not initialized")
			p := ansi.NewPalette(app.Flags.Color)
			i := p.BrightYellow.With(p.Italic).Sprintf("%s git init", app.Cmd)
			return fmt.Errorf("%w: use '%s' to setup", git.ErrGitNotInitialized, i)
		}

		return nil
	}
}

// HookGitSync synchronizes Git repository with current database state.
func HookGitSync(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		if err := ctx.Err(); err != nil {
			return err
		}

		if hasHelpArg(args) {
			_ = cmd.Help()
			return app.Failure()
		}

		log := app.Logger().With("hook", "git-sync", "cmd", Slug(cmd))

		if skippedBy := cmdWithAnnotation(cmd, AnnotationSkipGitSync); skippedBy != nil {
			log.Debug("skipping git sync", "skipped_by", Slug(skippedBy))
			return nil
		}

		log.Debug("checking for changes")
		ctx, cancel := context.WithTimeout(ctx, 100*time.Second)
		defer cancel()

		msg := cmd.Short
		if msg == "" {
			msg = cmd.Name()
		}

		if !app.GitEnabled() {
			log.Debug("git disabled in app config, skipping")
			return nil
		}

		app.Git.SetWriter(cmd.OutOrStdout())
		gm, err := app.Git.Manager()
		if err != nil {
			log.Error("git manager", "error", err)
			return err
		}

		return gitops.Sync(ctx,
			app,
			gm,
			gm.NewRepo(app.DBBaseName()).CommitMsg(git.RepoAction(msg), ""),
		)
	}
}

// HookGitPrune checks for differences between database and local repo and
// syncs them.
func HookGitPrune(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		if err := ctx.Err(); err != nil {
			return err
		}

		if hasHelpArg(args) {
			_ = cmd.Help()
			return app.Failure()
		}

		log := app.Logger().With("hook", "git-prune", "cmd", Slug(cmd))
		log.Debug("checking tracked repositories")

		app.Git.SetWriter(cmd.OutOrStdout())

		gm, err := app.Git.Manager()
		if err != nil {
			return err
		}

		sess := app.Session().
			WithConfirmation(true).
			WithValidation(true)

		for _, repoName := range gm.Repos() {
			repoLog := log.With("repo", repoName)
			sess.WithLogger(repoLog)

			root := gm.Root()
			repoPath := filepath.Join(root, repoName)
			gr := gitops.NewRepo(gm, repoName, sess, app.Flags.Color)

			dbPath := filepath.Join(app.Path.Home(), repoName+".db")

			if !files.Exists(dbPath) && files.Exists(repoPath) {
				repoLog.Warn("database missing; removing repository from tracking", "path", dbPath)

				if err := gm.Untrack(ctx, gr); err != nil {
					return err
				}
				continue
			}

			// database missing, git repo missing, but is tracked, remove from
			// tracked file.
			if !files.Exists(dbPath) && !files.Exists(repoPath) {
				repoLog.Warn("database missing, repo missing, removing from tracked file")
				_ = gm.Untrack(ctx, gr)
				continue
			}

			r, err := db.New(ctx, dbPath)
			if err != nil {
				repoLog.Error("database missing", "path", dbPath)
				return fmt.Errorf("hook git: %w", err)
			}

			gitops.RegisterHooks(r, app, gm, gr)

			if !files.Exists(repoPath) {
				repoLog.Warn("repository missing; recreating it",
					"path", repoPath,
				)

				if err := gitops.NewTrack(ctx, r, app, ui.NewDefaultConsole(app, app.Exit), gm, true); err != nil {
					return err
				}
				continue
			}

			bs, err := r.All(ctx)
			if err != nil {
				return err
			}

			if err := gitops.PruneRepo(ctx, gm, gr, bs, log); err != nil {
				if !errors.Is(err, git.ErrGitUpToDate) {
					return err
				}
				continue
			}

			r.Close()
		}

		return nil
	}
}

func HookGitEnsureTracked(app *application.App) HookE {
	return func(cmd *cobra.Command, _ []string) error {
		log := app.Logger().With("hook", "git-ensure-tracked", "cmd", Slug(cmd))
		dbName := app.DBBaseName()

		gm, err := app.Git.Manager()
		if err != nil {
			log.Warn("failed to get git manager", "error", err)
			return err
		}

		if gm.IsTracked(dbName) {
			log.Debug("database is tracked", "db", dbName)
			return nil
		}

		err = fmt.Errorf("%w: %q", git.ErrGitNotTracked, dbName)
		log.Warn("database is not tracked", "db", dbName, "error", err)

		return err
	}
}

// HookValidateRenameTarget rejects renaming the main or default database,
// since both are protected names the app relies on internally.
func HookValidateRenameTarget(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "validate-rename-target")

		strip := func(s string) string {
			return strings.TrimSuffix(s, filepath.Ext(s))
		}

		m := application.MainDBName
		if app.DBName == m {
			log.Warn("rename rejected", "database", m, "reason", "cannot rename main database")

			p := ansi.NewPalette(app.Flags.Color)
			return fmt.Errorf(
				"%w: cannot rename %s database",
				dbops.ErrInvalidRename,
				p.BrightYellow.With(p.Italic).Sprint(files.StripExts(m)),
			)
		}

		// Prevent renaming the default database file.
		base := app.DBBaseName()
		if strip(base) == strip(app.DefaultDB()) {
			log.Warn("rename rejected",
				"database", base,
				"reason", "cannot rename default database",
			)

			return fmt.Errorf("%w: cannot rename default database: %q",
				dbops.ErrInvalidRename, base,
			)
		}

		log.Debug("rename target validated", "database", base)

		return nil
	}
}

// HookGitEnableLogging returns a hook that enables git command logging.
func HookGitEnableLogging(app *application.App) Hook {
	return func(cmd *cobra.Command, args []string) {
		app.Git.SetWriter(cmd.OutOrStdout())
	}
}

// HookInjectApp returns a hook that injects the app into the command context.
func HookInjectApp(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "inject-app", "cmd", Slug(cmd))

		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
			log.Debug("context was nil, using background")
		}

		if _, err := application.FromContext(ctx); err == nil {
			log.Debug("app already in context, skipping")
			return nil
		}

		ctx, err := application.ToContext(ctx, app)
		if err != nil {
			return err
		}
		cmd.SetContext(ctx)

		log.Debug("app injected into context", "args", args)

		return nil
	}
}

// HookFormatter sets and registers the application output formatter from CLI
// flags.
func HookFormatter(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "formatter", "cmd", Slug(cmd))

		if skippedBy := cmdWithAnnotation(cmd, AnnotationSkipFormatter); skippedBy != nil {
			log.Debug("skipping UI formatter set", "skipped_by", Slug(skippedBy))
			return nil
		}

		isOutputFlagSet := cmd.Flags().Changed("output")
		if app.Flags.Menu && isOutputFlagSet {
			app.Menu.Format = app.Flags.Output
		}

		fm, err := formatter.New(formatter.Format(app.Menu.Format))
		if err != nil {
			return err
		}

		app.UI.SetFormatter(fm)
		log.Debug("formatter set and registered", "format", app.Menu.Format)

		return nil
	}
}

func HookFlagValidation(name string, supported []string) HookE {
	return func(cmd *cobra.Command, _ []string) error {
		if !cmd.Flags().Changed(name) {
			return nil
		}

		value, err := cmd.Flags().GetString(name)
		if err != nil {
			return err
		}

		if !slices.Contains(supported, value) {
			return InvalidErr(application.Name, "--"+name, value, supported, ErrInvalidOption)
		}

		return nil
	}
}

func HookOptValidation(name string, opts Options) HookE {
	return func(cmd *cobra.Command, _ []string) error {
		if !cmd.Flags().Changed(name) {
			return nil
		}

		value, err := cmd.Flags().GetString(name)
		if err != nil {
			return err
		}

		for flag := range strings.SplitSeq(value, ",") {
			flag = strings.ReplaceAll(flag, "!", "")
			_, ok := opts.Resolve(flag)
			if !ok {
				return InvalidErr(application.Name, "--"+name, value, opts.Names(), ErrInvalidOption)
			}
		}

		return nil
	}
}

func HookEnsureAppInitialize(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		if exit := dispatch(cmd, app); exit {
			return nil
		}

		p := ansi.NewPalette(app.Flags.Color)
		command := p.BrightYellow.With(p.Italic).
			Sprintf("%s init", app.Cmd)

		mainDBPath := filepath.Join(app.Path.Data, application.MainDBName)
		if files.Exists(app.Path.Home()) && !files.Exists(mainDBPath) {
			return fmt.Errorf("%w: run '%s' for setup", application.ErrMainNotFound, command)
		}

		if files.Exists(app.Path.Home()) {
			return nil
		}

		return fmt.Errorf("%w: run '%s' for setup", application.ErrAppNoSetup, command)
	}
}

// HookGitManager returns a hook that initializes and attaches the git manager
// when git is enabled.
func HookGitManager(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "git-manager", "cmd", Slug(cmd))

		gm, err := gitops.NewManager(app)
		if err != nil {
			return err
		}

		app.Git.SetManager(gm)
		log.Debug("git manager initialized and attached")

		return nil
	}
}

// HookAppCfgVal validates application configuration unless skipped by an
// annotation.
func HookAppCfgVal(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "app-cfg-validation", "cmd", Slug(cmd))

		if skippedBy := cmdWithAnnotation(cmd, AnnotationSkipAppCfg); skippedBy != nil {
			log.Debug("skipping config validation", "skipped_by", Slug(skippedBy))
			return nil
		}

		fn := func(name, value string, opts []string) error {
			return InvalidErr(app.Name, name, value, opts, application.ErrInvalidConfig)
		}

		if _, ok := frame.Lookup(app.UI.Border.Type); !ok {
			return fn("ui.border.type", app.UI.Border.Type.String(), frame.Borders())
		}

		p := ansi.NewPalette(app.Flags.Color)
		if _, ok := p.Lookup(app.UI.Border.Color); !ok {
			return fn("ui.border.color", app.UI.Border.Color, p.Colors())
		}

		if err := application.LoadGlyphs(app); err != nil {
			return fn("ui.glyphs", app.UI.GlyphMode.String(), formatter.ValidGlyphs())
		}

		f := append(formatter.Formatters(), application.OutputFormat)
		if _, ok := formatter.Lookup(formatter.Format(app.UI.Format())); !ok {
			return fn("ui.format", app.UI.Format(), f)
		}

		if _, ok := formatter.Lookup(formatter.Format(app.Menu.Format)); !ok {
			return fn("menu.format", app.Menu.Format, f)
		}

		return nil
	}
}

func HookGitReadmeEnable(app *application.App) HookE {
	return func(cmd *cobra.Command, args []string) error {
		log := app.Logger().With("hook", "git-readme", "cmd", Slug(cmd))

		if skippedBy := cmdWithAnnotation(cmd, AnnotationSkipGitReadme); skippedBy != nil {
			log.Debug("skipping git readme check", "skipped_by", Slug(skippedBy))
			return nil
		}

		if !app.Git.Readme.Enabled {
			log.Debug("git readme is disabled")
			return gitops.ErrGitReadmeDisable
		}

		log.Debug("git readme is enabled")

		return nil
	}
}

func HookGitLoggingStatus(app *application.App) Hook {
	return func(cmd *cobra.Command, args []string) {
		fmt.Fprintln(os.Stdout, app.Git.Logging())
	}
}

func HookGitStatus(app *application.App) Hook {
	return func(cmd *cobra.Command, args []string) {
		fmt.Fprintln(os.Stdout, app.Git.Status())
	}
}

func HookCompletion(opts Options) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return opts.Names(), cobra.ShellCompDirectiveNoFileComp
	}
}

// InvalidErr returns a formatted validation error detailing the invalid value
// and supported options.
func InvalidErr(root, name, value string, supported []string, err error) error {
	newErr := func(opts string) error {
		return fmt.Errorf("%w %s: %q, opts: %s", err, name, value, opts)
	}

	// With no options, the message is exactly the text before the first option.
	indent := strings.Repeat(" ", txt.VisibleWidth(root+": "+newErr("").Error()))

	width := max(terminal.NewSize().Width()-len(indent), 30) // termWidth returns 0 when not a terminal
	opts := strings.ReplaceAll(WrapAtWidth(supported, width), "\n", "\n"+indent)

	return newErr(opts)
}

func Slug(c *cobra.Command) string {
	return strings.ReplaceAll(c.CommandPath(), " ", "-")
}

// checkDatabaseLocked checks if the database is locked.
func checkDatabaseLocked(p string) error {
	err := locker.IsLocked(p)
	if err != nil {
		if errors.Is(err, locker.ErrFileLocked) {
			return ErrDBUnlockFirst
		}
		return err
	}

	return nil
}

func dispatch(cmd *cobra.Command, app *application.App) bool {
	log := app.Logger().With("cmd", Slug(cmd), "stage", "dispatch")

	// Skip Home initialized check
	if cmd.CommandPath() == app.Cmd+" init" {
		log.Debug("skipping initialized check")
		return true
	}

	// Skip DB check if explicitly unlocking
	if unlock, _ := cmd.Flags().GetBool("unlock"); unlock {
		log.Debug("ensuring database dispatch", "unlock", unlock)
		return true
	}

	return false
}

func hasHelpArg(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "-h", "--help", "help":
			return true
		}
	}

	return false
}

// cmdWithAnnotation walks up the command tree and returns the first command
// whose annotation matches the given key.
func cmdWithAnnotation(cmd *cobra.Command, key string) *cobra.Command {
	for c := cmd; c != nil; c = c.Parent() {
		if c.Annotations[key] == "true" {
			return c
		}
	}
	return nil
}
