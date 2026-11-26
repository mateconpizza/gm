// Package application manages application-wide settings, paths, and environment variables.
package application

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"

	files "github.com/mateconpizza/gofiles"

	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/session"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/bookio"
	"github.com/mateconpizza/gm/pkg/git"
)

var (
	ErrDatabaseNameNotSet  = errors.New("database name not set")
	ErrDatabaseInvalidName = errors.New("database name invalid")
	ErrDatabasePathNotSet  = errors.New("database path not set")
	ErrInvalidConfig       = errors.New("invalid config")
	ErrAppNoSetup          = errors.New("not initialized")
	ErrMainNotFound        = errors.New("main database not found")
)

const (
	Name           string = "gomarks"        // Default name of the application
	Command        string = "gm"             // Default name of the executable
	MainDBName     string = "main.db"        // Default name of the main database
	ConfigFilename string = "config.yml"     // Default config filename
	OutputFormat   string = "frame"          // Default output format
	EnvHome        string = "GOMARKS_HOME"   // Default Environment variable for app home
	EnvEditor      string = "GOMARKS_EDITOR" // Default Environment variable for app editor
)

type (
	App struct {
		Name   string          `json:"name"          yaml:"-"`             // Name of the application
		DBName string          `json:"db"            yaml:"db,omitempty"`  // Database name
		Cmd    string          `json:"cmd"           yaml:"cmd"`           // Name of the executable
		UI     *UI             `json:"ui"            yaml:"ui"`            // UI
		Info   *Information    `json:"data"          yaml:"-"`             // Application information
		Env    *Env            `json:"env"           yaml:"-"`             // Application environment variables
		Path   *Path           `json:"path"          yaml:"-"`             // Application path
		Flags  *Flags          `json:"-"             yaml:"-"`             // Command line flags
		Menu   *menucfg.Config `json:"menu"          yaml:"menu"`          // Menu configuration
		Git    *git.Config     `json:"git,omitempty" yaml:"git,omitempty"` // Git configuration

		session     *session.Session
		logger      *slog.Logger
		initialized bool
	}

	Information struct {
		URL     string `json:"url"`     // Project homepage or repository URL.
		Title   string `json:"title"`   // Human-readable application title.
		Tags    string `json:"tags"`    // Comma-separated keywords describing the application.
		Short   string `json:"desc"`    // Short application description.
		Long    string `json:"long"`    // Long application description.
		Version string `json:"version"` // Application semantic version.
		Commit  string `json:"commit"`  // Git commit hash used for the build.
		Date    string `json:"date"`    // Build timestamp in UTC.
	}

	Env struct {
		Home   string `json:"home"`   // Environment variable for the home directory
		Editor string `json:"editor"` // Environment variable for the preferred editor
	}
)

func NewApp(dataHome string) *App {
	return &App{
		Path: &Path{
			Data: dataHome,
		},
		session: session.New(),
		logger:  slog.Default(),
	}
}

// Initialize prepares the config after flags are parsed.
func (app *App) Initialize() {
	if app.initialized {
		return
	}

	if err := app.SetDatabase(app.DBName); err != nil {
		panic(err)
	}

	app.initialized = true
}

// Setup initializes all filesystem paths for the application.
func (app *App) Setup() error {
	dataHomePath, err := loadDataPath(app.Name, app.Env.Home)
	if err != nil {
		return err
	}

	// set app home
	app.Path.Data = dataHomePath

	// set main database path and name
	return app.SetDatabase(app.DBName)
}

// Load loads the user configurations file.
func (app *App) Load() error {
	log := app.Logger().With("fn", "load-config")

	err := getConfig(app.Path.ConfigFile(), app)
	if err != nil &&
		!errors.Is(err, os.ErrNotExist) &&
		!errors.Is(err, ErrInvalidConfig) {
		return err
	}

	switch {
	case errors.Is(err, os.ErrNotExist):
		log.Debug("config file not found, using defaults", "file", filepath.Base(app.Path.ConfigFile()))
	case errors.Is(err, ErrInvalidConfig):
		log.Warn("config file is invalid, using defaults", "error", err)
	default:
		log.Debug("config loaded", "file", filepath.Base(app.Path.ConfigFile()))
	}

	app.Flags.Output = app.Format()

	// update default database
	return app.SetDatabase(app.DBName)
}

func (app *App) WriteConfig(force bool) error {
	app.DBName = app.DBBaseName()

	cfg := *app

	if !git.Initialized(app.Path.Git()) {
		cfg.Git = nil
	} else if app.Git != nil {
		gitCfg := *app.Git

		if gitCfg.Readme != nil && !gitCfg.Readme.Enabled {
			gitCfg.Readme = nil
		}

		cfg.Git = &gitCfg
	}

	return writeYAML(app.Path.ConfigFile(), &cfg, force)
}

// Validate validates the configuration file.
func (app *App) Validate() error {
	if app.DBName == "" {
		return ErrDatabaseNameNotSet
	}
	if files.StripExts(app.DBName) == "" {
		return ErrDatabaseInvalidName
	}
	if app.Path.DB() == "" {
		return ErrDatabasePathNotSet
	}
	return nil
}

// PrettyVersion formats version information.
func (app *App) PrettyVersion() string {
	name := app.Name
	if app.Flags.Color {
		name = ansi.BrightBlue.Wrap(app.Name, ansi.Bold)
	}

	ver := app.Version()
	if ver != "dev" {
		ver = "v" + ver
	}

	if app.Flags.Verbose == 0 {
		return fmt.Sprintf(
			"%s %s %s/%s\n",
			name,
			ver,
			runtime.GOOS,
			runtime.GOARCH,
		)
	}

	var sb strings.Builder

	fmt.Fprintf(&sb, "%s %s\n\n", name, ver)

	w := tabwriter.NewWriter(&sb, 0, 0, 2, ' ', 0)

	if app.Info.Commit != "" && app.Info.Commit != "none" {
		fmt.Fprintf(w, "commit:\t%s\n", app.Info.Commit)
	}

	if app.Info.Date != "" && app.Info.Date != "unknown" {
		fmt.Fprintf(w, "built:\t%s\n", app.Info.Date)
	}

	fmt.Fprintf(w, "go version:\t%s\n", runtime.Version())
	fmt.Fprintf(w, "platform:\t%s/%s\n", runtime.GOOS, runtime.GOARCH)

	_ = w.Flush()

	return sb.String()
}

// SetDatabase sets the database name and path.
func (app *App) SetDatabase(name string) error {
	name = filepath.Clean(name)
	app.DBName = files.StripExts(name)
	if app.DBName == "" {
		return ErrDatabaseNameNotSet
	}
	if filepath.Ext(app.DBName) != ".db" {
		app.DBName += ".db"
	}
	if app.Path.Data == "" {
		return ErrDatabasePathNotSet
	}
	app.Path.Database = filepath.Join(app.Path.Data, app.DBName)
	return nil
}

func (app *App) DBBaseName() string             { return files.StripExts(app.DBName) }
func (app *App) CreatePaths() error             { return app.Path.setup() }
func (app *App) GitEnabled() bool               { return app.Git.Enabled }
func (app *App) Version() string                { return app.Info.Version }
func (app *App) Command() string                { return app.Cmd }
func (app *App) Abort() error                   { return ErrActionAborted }
func (app *App) Failure() error                 { return ErrExitFailure }
func (app *App) Exit(err error)                 { Exit(err) }
func (app *App) Formatter() formatter.Formatter { return app.UI.formatter }
func (app *App) Glyphs() *formatter.Glyphs      { return app.UI.glyphs }
func (app *App) Format() string                 { return app.UI.Format }
func (app *App) Session() *session.Session      { return app.session }

func (app *App) Logger() *slog.Logger {
	if app.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return app.logger
}

func (app *App) Example(template string) string {
	return strings.NewReplacer(
		"{cmd}", app.Cmd,
		"{version}", app.Version(),
		"{db}", app.DBBaseName(),
	).Replace(template)
}

func (app *App) DefaultDB() string {
	tempApp := NewApp("")
	r, _ := os.Open(app.Path.ConfigFile())
	err := bookio.ReadYAML(r, tempApp)
	if err != nil {
		// config not found, use main defaults
		return MainDBName
	}
	return tempApp.DBBaseName()
}

func (app *App) Databases() []string {
	f, _ := files.FindByExtension(app.Path.Home(), ".db")
	return f
}

func (app *App) WithHomePath(path string) *App {
	app.Path.Data = path
	return app
}

func (app *App) WithDatabasePath(path string) *App {
	app.Path.Database = path
	return app
}

func (app *App) WithFormatter(f formatter.Formatter) *App {
	app.UI.formatter = f
	return app
}

func (app *App) WithGlyphs(g *formatter.Glyphs) *App {
	app.UI.glyphs = g
	return app
}

func New(info *Information) *App {
	slog.SetDefault(slog.New(slog.DiscardHandler))

	return &App{
		Name:   Name,
		Cmd:    Command,
		DBName: MainDBName,
		UI:     NewUI(),
		Flags:  &Flags{},
		Info:   info,
		Path:   NewPath(),
		Git: git.NewConfig(
			git.WithConfigGlyphs(bookio.DefaultGlyphs),
			git.WithConfigSummary(bookio.DefaultSummary),
		),
		Env: &Env{
			Home:   EnvHome,
			Editor: EnvEditor,
		},
		Menu:    menucfg.NewDefault(),
		logger:  slog.New(slog.DiscardHandler),
		session: session.New(),
	}
}

func NewInfo(version, commit, date string) *Information {
	return &Information{
		Version: version,
		Commit:  commit,
		Date:    date,
		URL:     "https://github.com/mateconpizza/gm",
		Title:   "Gomarks: A bookmark manager",
		Tags:    "awesome,bookmarks,cli,golang",
		Short:   "simple yet powerful bookmark manager for your terminal",
		Long: `CLI tool for managing bookmarks from the terminal.

Add, search, tag, and organize bookmarks, with an interactive menu,
git-backed sync, and support for multiple databases.`,
	}
}
