package dbops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	menu "github.com/mateconpizza/go-fzf"
	files "github.com/mateconpizza/gofiles"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/locker"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/pkg/ansi"
)

var ErrNoItems = errors.New("no items")

type (
	// Selector encapsulates options for listing and picking databases or backups.
	Selector struct {
		app        *application.App
		root       string
		ext        string
		exclutions []string
		filter     func(string) bool
		preview    string

		itemFormatter ItemFormatter
		itemDecorator ItemDecorator

		opts   []menu.Option
		logger *slog.Logger
	}

	ItemDecorator func(string) string

	ItemFormatter func(ctx context.Context, p *ansi.Palette, path string, w int) string
)

func NewSelector(app *application.App, root string) *Selector {
	return &Selector{
		app:  app,
		root: root,
		ext:  "db",
		opts: make([]menu.Option, 0),
	}
}

// NewDatabaseSelector creates a default selector for main databases.
func NewDatabaseSelector(app *application.App) *Selector {
	return &Selector{
		app:           app,
		root:          app.Path.Home(),
		ext:           "db",
		preview:       app.Command() + " db info --db {1} --color=always",
		itemFormatter: formatDatabaseFn,
	}
}

// NewBackupSelector creates a selector specifically for backup files.
func NewBackupSelector(app *application.App) *Selector {
	return &Selector{
		app:           app,
		root:          app.Path.Backup(),
		ext:           "db",
		preview:       app.Command() + " --color=always --db=./backup/{1} db info",
		itemFormatter: formatBackupFn,
	}
}

// NewDatabaseEncryptedSelector creates a selector specifically for encrypted
// backup files.
func NewDatabaseEncryptedSelector(app *application.App) *Selector {
	return &Selector{
		app:           app,
		root:          app.Path.Home(),
		ext:           locker.Extension.String(),
		itemFormatter: formatBackupFn,
	}
}

// NewBackupEncryptedSelector creates a default selector for encrypted
// databases.
func NewBackupEncryptedSelector(app *application.App) *Selector {
	return &Selector{
		app:           app,
		root:          app.Path.Backup(),
		ext:           locker.Extension.String(),
		itemFormatter: formatBackupFn,
	}
}

// WithItemDecorator allows overriding the external modifier format function.
func (s *Selector) WithItemDecorator(fn ItemDecorator) *Selector {
	s.itemDecorator = fn
	return s
}

func (s *Selector) WithOpts(opts ...menu.Option) *Selector {
	s.opts = append(s.opts, opts...)
	return s
}

func (s *Selector) WithRoot(path string) *Selector {
	s.root = path
	return s
}

func (s *Selector) WithExtension(ext string) *Selector {
	s.ext = ext
	return s
}

func (s *Selector) WithItemFormatter(fn ItemFormatter) *Selector {
	s.itemFormatter = fn
	return s
}

func (s *Selector) WithExclutions(exc ...string) *Selector {
	s.exclutions = append(s.exclutions, exc...)
	return s
}

func (s *Selector) WithFilter(fn func(string) bool) *Selector {
	s.filter = fn
	return s
}

func (s *Selector) WithLogger(l *slog.Logger) *Selector {
	if l != nil {
		s.logger = l
	}
	return s
}

// Select runs the interactive picker dialog.
func (s *Selector) Select(ctx context.Context, opts ...menu.Option) ([]string, error) {
	dbs, err := files.ListWithExclude(s.root, s.ext, s.exclutions...)
	if err != nil {
		return nil, err
	}

	if s.filter != nil {
		filtered := make([]string, 0, len(dbs))
		for i := range dbs {
			if s.filter(dbs[i]) {
				filtered = append(filtered, dbs[i])
			}
		}

		dbs = filtered
	}

	if len(dbs) == 0 {
		return nil, ErrNoItems
	}

	var maxWidth int
	for _, path := range dbs {
		name := files.StripExts(filepath.Base(path))
		maxWidth = max(maxWidth, utf8.RuneCountInString(name))
	}

	if s.itemFormatter == nil {
		s.itemFormatter = defaultFmt
	}

	formatItem := func(path string) string {
		formatted := s.itemFormatter(ctx, ansi.NewPalette(s.app.Flags.Color), path, maxWidth)

		if s.itemDecorator != nil {
			return s.itemDecorator(formatted)
		}

		return formatted
	}

	opts = append(opts, defaultMenuOpts(s)...)
	opts = append(opts, s.opts...)
	opts = append(opts, menu.WithLogger(s.log()))

	m := picker.New[string](s.app, opts...)
	m.SetFormatter(formatItem)

	selected, err := m.Select(ctx, dbs)
	if errors.Is(err, menu.ErrActionAborted) {
		return nil, application.ErrActionAborted
	}

	return selected, nil
}

func (s *Selector) log() *slog.Logger {
	if s.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.logger
}

func defaultMenuOpts(s *Selector) []menu.Option {
	return append([]menu.Option{},
		menu.WithHeaderKeymaps(),
		menu.WithPreviewWindow("right,45%"),
		menu.WithPreviewCmd(s.preview),
	)
}

func defaultFmt(_ context.Context, _ *ansi.Palette, path string, _ int) string {
	return path
}

func LoadFromMenu(ctx context.Context, app *application.App) error {
	load := menu.NewKeymap().
		WithBind(menu.KeyEnter).
		WithDesc("load").
		WithBecome(app.Command() + " --menu --db={1} --output=" + app.Menu.Format + " --color=" + app.Flags.ColorStr)

	setDefault := menu.NewKeymap().
		WithBind(menu.KeyCtrlS).
		WithDesc("set-as-default").
		WithExecute(app.Command() + " db use {1}")

	_, err := NewDatabaseSelector(app).
		WithOpts(menu.WithKeybinds(load, setDefault)).
		WithLogger(app.Logger().With("selector", "database")).
		Select(ctx)
	if err != nil {
		return err
	}

	return nil
}

// selectBackupsInteractive prompts user for backup selection.
func selectBackupsInteractive(ctx context.Context, d *deps.Deps, fs []string) ([]string, error) {
	c, p := d.Console(), d.Console().Palette()

	for {
		opt, err := c.Choose(ctx, p.BrightRed.Wrap("remove", p.Bold)+" backups?", []string{"all", "no", "select"}, "n")
		if err != nil {
			return nil, err
		}

		switch strings.ToLower(opt) {
		case "no":
			c.ReplaceLine(c.Warning(p.BrightYellow.Sprint("skipping") + " backup/s").StringReset())
			return nil, nil
		case "all":
			return fs, nil
		case "select":
			return selectBackupsToRemove(ctx, d, fs)
		}
	}
}

// selectBackupsToRemove displays interactive menu for backup selection.
func selectBackupsToRemove(ctx context.Context, d *deps.Deps, fs []string) ([]string, error) {
	app, err := d.Application(ctx)
	if err != nil {
		return nil, err
	}

	log := app.Logger().With("op", "select-backups-to-remove")

	log.Debug("preparing backup selection",
		"available", len(fs),
		"all", app.Flags.All,
	)

	if app.Flags.Yes || app.Flags.Force {
		log.Debug("skipping interactive selection", "selected", len(fs))
		return fs, nil
	}

	c := d.Console()
	c.SetReader(os.Stdin)
	c.SetWriter(os.Stdout)

	all := app.Flags.All
	filter := func(s string) bool {
		if all {
			return true
		}

		base := filepath.Base(s)
		_, name, _ := strings.Cut(base, "_")
		return name == filepath.Base(app.Path.DB())
	}

	header := func() string {
		if all {
			return "all"
		}
		return app.DBBaseName()
	}

	log.Debug("selecting backups", "database", header())

	p := c.Palette()
	selected, err := NewBackupSelector(app).
		WithFilter(filter).
		WithOpts(
			menu.WithMultiSelection(),
			menu.WithHeader(fmt.Sprintf(
				"select backup/s from %q %s %s",
				header(),
				app.UI.Glyphs().Sep,
				p.BrightRed.Wrap("this action cannot be undone", p.Bold),
			)),
		).
		WithLogger(log.With("selector", "backup")).
		Select(ctx)
	if err != nil {
		log.Debug("backup selection failed", "error", err)
		return nil, err
	}

	log.Debug("backups selected", "count", len(selected))

	return selected, nil
}
