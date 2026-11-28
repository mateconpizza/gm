// Package db provides the model of the configuration for a database.
package db

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

type (
	// SQLite implements the Repository interface.
	SQLite struct {
		DB        *sqlx.DB `json:"-"`
		Cfg       *Cfg     `json:"db"`
		closeOnce sync.Once
		logger    *slog.Logger
	}

	options struct {
		logger *slog.Logger
	}

	Option func(*options)
)

// New returns a new SQLiteRepository from an existing database path.
func New(ctx context.Context, p string, opts ...Option) (*SQLite, error) {
	return newRepository(ctx, p, func(path string) error {
		if !fileExists(path) {
			return fmt.Errorf("%w: %q", ErrDBNotFound, filepath.Base(path))
		}
		return nil
	}, opts...)
}

func (r *SQLite) Name() string             { return r.Cfg.Name }
func (r *SQLite) BaseName() string         { return strings.TrimSuffix(r.Cfg.Name, filepath.Ext(r.Cfg.Name)) }
func (r *SQLite) Fullpath() string         { return r.Cfg.Fullpath() }
func (r *SQLite) SetLogger(l *slog.Logger) { r.logger = l }

func WithLogger(l *slog.Logger) Option {
	return func(o *options) {
		if l != nil {
			o.logger = l
		}
	}
}

func applyOpts(opts []Option) options {
	o := options{logger: slog.Default()}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// Close closes the SQLite database connection and logs any errors encountered.
func (r *SQLite) Close() {
	log := r.logger.With("stage", "db-close", "name", r.Name())

	r.closeOnce.Do(func() {
		log.Debug("closing database")

		if err := r.DB.Close(); err != nil {
			log.Error("closing database failed", "error", err)
		}

		manager.Unregister(r.Name())
		log.Debug("database closed")
	})
}

// newSQLiteRepository returns a new SQLiteRepository.
func newSQLiteRepository(db *sqlx.DB, cfg *Cfg, l *slog.Logger) *SQLite {
	return &SQLite{DB: db, Cfg: cfg, logger: l}
}

// Init initializes a new SQLiteRepository at the provided path.
func Init(ctx context.Context, p string, opts ...Option) (*SQLite, error) {
	return newRepository(ctx, p, func(path string) error {
		if fileExists(path) {
			return fmt.Errorf("%w: %q", ErrDBExists, path)
		}
		return nil
	}, opts...)
}

// newRepository returns a new SQLiteRepository from the provided path.
func newRepository(ctx context.Context, p string, validate func(string) error, opts ...Option) (*SQLite, error) {
	if p == "" {
		return nil, fmt.Errorf("%w: %q", ErrDBNotFound, p)
	}

	o := applyOpts(opts)
	log := o.logger.With("cmp", "db")
	openLog := log.With("stage", "open", "path", p)
	openLog.Debug("opening database")

	if err := validate(p); err != nil {
		return nil, err
	}

	c, err := NewSQLiteCfg(p)
	if err != nil {
		return nil, fmt.Errorf("create database config: %w", err)
	}

	db, err := Connect(ctx, p, c)
	if err != nil {
		return nil, fmt.Errorf("opening database %q: %w", c.Name, err)
	}

	r := newSQLiteRepository(db, c, log)

	ms, err := LoadMigrations(r.logger)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("loading migrations: %w", err)
	}

	openLog.Debug("migrations loaded", "count", len(ms))

	if err := Migrate(ctx, r, ms); err != nil {
		_ = db.Close()
		return nil, err
	}

	manager.Register(c.Name, r)

	openLog.Debug("database opened")

	return r, nil
}

// buildSQLiteDSN constructs a SQLite Data Source Name from a file path and
// optional parameters.
func buildSQLiteDSN(path string, params map[string]string) string {
	queryParams := url.Values{}
	for key, value := range params {
		queryParams.Add(key, value)
	}

	if len(queryParams) == 0 {
		return path
	}

	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}

	return fmt.Sprintf("%s%s%s", path, separator, queryParams.Encode())
}

// Connect opens a SQLite database at the specified path and verifies
// the connection, returning the database handle or an error.
func Connect(ctx context.Context, path string, cfg *Cfg) (*sqlx.DB, error) {
	isTestingMode := strings.Contains(path, "mode=memory") || path == ":memory:"

	dbParams := map[string]string{
		"_journal_mode": "WAL",    // enable multi-thread safe mode with wal
		"_foreign_keys": "on",     // enforce foreign key constraints
		"_synchronous":  "NORMAL", // balance performance and durability
		"_busy_timeout": "5000",   // set a timeout for a busy database
	}

	dsn := buildSQLiteDSN(path, dbParams)

	// testing mode
	if isTestingMode {
		dsn = buildSQLiteDSN(path, map[string]string{
			"_foreign_keys": "on",     // enforce foreign key constraints
			"_synchronous":  "NORMAL", // wait for I/O operations to finish, but not for the file system to sync
			"cache":         "shared", // allow multiple connections to share the same in-memory cache
		})

		// add more open conns for t.Parallel(), without this, tests will hang.
		cfg.MaxOpenConns = 10
	}

	db, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	// Connection pool tuning
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.MaxLifetimeConn)

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("%w: on ping context", err)
	}

	return db, nil
}

// Cfg represents the configuration for a SQLite database.
type Cfg struct {
	Name            string `json:"name"` // Name of the SQLite database
	Path            string `json:"path"` // Path to the SQLite database
	MaxOpenConns    int
	MaxIdleConns    int
	MaxLifetimeConn time.Duration
}

// NewSQLiteCfg returns the default settings for the database.
func NewSQLiteCfg(p string) (*Cfg, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve %q: %w", p, err)
	}

	baseDir := filepath.Dir(abs)

	return &Cfg{
		Path:            baseDir,
		Name:            ensureDBSuffix(filepath.Base(abs)),
		MaxOpenConns:    1,
		MaxIdleConns:    1,
		MaxLifetimeConn: time.Hour,
	}, nil
}

// Fullpath returns the full path to the SQLite database.
func (c *Cfg) Fullpath() string { return filepath.Join(c.Path, c.Name) }

// Exists returns true if the SQLite database exists.
func (c *Cfg) Exists() bool { return fileExists(c.Fullpath()) }

// Open returns the tracked connection for path, or opens one if none exists.
func Open(ctx context.Context, path string) (r *SQLite, err error) {
	if r, ok := Get(filepath.Base(path)); ok {
		return r, nil
	}

	r, err = New(ctx, path)
	if err != nil {
		return nil, err
	}

	return r, nil
}
