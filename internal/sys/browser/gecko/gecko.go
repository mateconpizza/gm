// Package gecko provides functionalities for importing bookmarks from
// Gecko-based web browsers like Firefox.
package gecko

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	files "github.com/mateconpizza/gofiles"
	"github.com/mateconpizza/rotato"
	ini "gopkg.in/ini.v1"

	"github.com/mateconpizza/gm/internal/sys/browser"
	browserpath "github.com/mateconpizza/gm/internal/sys/browser/paths"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/db"
)

var (
	ErrBrowserIsOpen           = errors.New("browser is open")
	ErrBrowserConfigPathNotSet = errors.New("browser config path not set")
	ErrDatabaseLocked          = errors.New("database is locked")
)

const Engine string = "gecko"

var _ browser.Browser = (*Browser)(nil)

var ignoredPrefixes = []string{
	"about:",
	"apt:",
	"chrome://",
	"file://",
	"place:",
	"vivaldi://",
	"moz-extension://",
}

var Specs = []browser.Spec{
	{
		Name: "Firefox",
		Dirs: []string{
			".mozilla/firefox",
			".config/mozilla/firefox",
			browserpath.FlatpakHome("org.mozilla.firefox", ".mozilla/firefox"),
			browserpath.SnapCommon("firefox", ".mozilla/firefox"),
		},
	},
	{
		Name: "Zen",
		Dirs: []string{
			".zen",
			".config/zen",
			browserpath.FlatpakHome("app.zen_browser.zen", ".zen"),
		},
	},
	{
		Name: "Waterfox",
		Dirs: []string{
			".waterfox",
			".config/waterfox",
			browserpath.FlatpakHome("net.waterfox.waterfox", ".waterfox"),
		},
	},
	{
		Name: "LibreWolf",
		Dirs: []string{
			".librewolf",
			".config/librewolf/librewolf",
			browserpath.FlatpakHome("io.gitlab.librewolf-community", ".librewolf"),
		},
	},
	{
		Name: "Floorp",
		Dirs: []string{
			".floorp",
			".config/floorp",
			browserpath.FlatpakHome("one.ablaze.floorp", ".floorp"),
		},
	},
	{
		Name: "Mullvad",
		Dirs: []string{
			".mullvad-browser",
			".config/mullvad-browser",
			".var/app/net.mullvad.MullvadBrowser/.mullvad-browser",
		},
	},
	{
		Name: "Tor Browser",
		Dirs: []string{
			".tor-browser",
			".local/share/torbrowser",
			".local/share/torbrowser/tbb/x86_64/tor-browser/Browser/TorBrowser/Data/Browser",
		},
	},
	{
		Name: "Pale Moon",
		Dirs: []string{
			".moonchild productions/pale moon",
			".config/palemoon",
		},
	},
	{
		Name: "Basilisk",
		Dirs: []string{
			".basilisk",
			".config/basilisk",
			".basilisk-dev/basilisk",
			".config/basilisk-dev/basilisk",
		},
	},
}

// Defaults returns the built-in Gecko browsers.
func Defaults() []browser.Browser {
	bs := make([]browser.Browser, 0, len(Specs))
	for _, s := range Specs {
		bs = append(bs, New(s.Name, s.Dirs...))
	}
	return bs
}

// Custom returns a Gecko browser installed in a non-standard directory.
func Custom(name, dir string) *Browser { return New(txt.Capitalize(name), dir) }

type Browser struct {
	name    string
	dirs    []string
	manager *browser.Manager
	logger  *slog.Logger
}

func New(name string, dirs ...string) *Browser {
	return &Browser{
		name: name,
		dirs: dirs,
		manager: browser.NewManager(
			browser.WithExtractor(profileExtractor),
			browser.WithProcessor(profileProcessor),
		),
	}
}

func (b *Browser) Name() string             { return b.name }
func (b *Browser) String() string           { return ansi.BrightRed.Sprint(b.name) }
func (b *Browser) Engine() string           { return Engine }
func (b *Browser) SetLogger(l *slog.Logger) { b.logger = l.With("cmp", "gecko") }

func (b *Browser) Profiles(ctx context.Context) ([]*browser.Profile, error) {
	log := b.log().With("stage", "profile-list")

	profilesPath, bookmarksPath, err := b.resolve()
	if err != nil {
		log.Error("processing-path", "error", err)
		return nil, err
	}

	m := b.manager
	profiles, err := m.Extractor(b.log(), profilesPath)
	if err != nil {
		log.Error("profile-extractor", "error", err)
		return nil, err
	}

	processed, skipped := 0, 0

	for name, hash := range profiles {
		if err := ctx.Err(); err != nil {
			log.Debug("profile import canceled",
				"processed", processed,
				"skipped", skipped,
				"error", err,
			)
			return nil, err
		}

		prof := m.New(name, hash, fmt.Sprintf(bookmarksPath, hash), b.Name(), b.Engine())
		if err := m.Processor(ctx, log, prof); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				log.Error("failed to process browser profile",
					"profile", name,
					"error", err,
				)
				return nil, err
			}

			skipped++
			log.Debug("skipping profile",
				"profile", name,
				"reason", "bookmarks database not found",
			)

			continue
		}

		if len(prof.Bookmarks) == 0 {
			skipped++
			log.Debug("skipping profile",
				"profile", name,
				"reason", "no bookmarks found",
			)
			continue
		}

		m.Register(prof)
		processed++
	}

	log.Debug("profile import completed",
		"processed", processed,
		"skipped", skipped,
	)

	return m.Profiles(), nil
}

// resolve returns the profiles and bookmarks locations of the first
// installation directory that exists.
func (b *Browser) resolve() (profiles, bookmarks string, err error) {
	for _, dir := range b.dirs {
		p, err := browserpath.GeckoProfilePath(dir)
		if err != nil {
			return "", "", err
		}
		if files.Exists(p) {
			pp, err := browserpath.GeckoBookmarkPath(dir)
			if err != nil {
				return "", "", err
			}
			return p, pp, nil
		}
	}

	return "", "", fmt.Errorf("%w: %q", browser.ErrNoProfiles, b.name)
}

func (b *Browser) log() *slog.Logger {
	if b.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return b.logger
}

type geckoBookmark struct {
	FK     int    `db:"fk"`
	Parent int    `db:"parent"`
	Title  string `db:"title"`
	URL    string `db:"url"`
	Tags   string `db:"tags"`
}

// openSQLite opens the SQLite database and returns a *sql.DB object.
func openSQLite(ctx context.Context, l *slog.Logger, profileName, dbPath string) (*sqlx.DB, error) {
	l = l.With("stage", "open-sqlite", "path", dbPath)

	cfg, err := db.NewSQLiteCfg(fmt.Sprintf("file:%s?cache=shared", dbPath))
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()

	s := rotato.New(
		rotato.WithPrefix(profileName),
		rotato.WithMessage("connecting to database..."),
		rotato.WithPrefixDecorator(func(mesg string) string {
			remaining := max(time.Until(deadline).Round(time.Second), 0)
			return mesg + " " + rotato.CountdownDecorator(remaining)
		}),
	)
	s.Start(ctx)
	defer s.Done()

	r, err := db.Connect(ctx, dbPath, cfg)
	if err != nil {
		l.Error("connecting to database failed", "error", err)
		s.Fail("connecting to database failed")

		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrBrowserIsOpen
		}

		if strings.Contains(err.Error(), ErrDatabaseLocked.Error()) {
			return nil, ErrBrowserIsOpen
		}

		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	return r, nil
}

// isNonGenericURL checks if the given URL is a non-generic URL based on a set
// of ignored prefixes.
func isNonGenericURL(url string) bool {
	return slices.ContainsFunc(ignoredPrefixes, func(prefix string) bool {
		return strings.HasPrefix(url, prefix)
	})
}

// queryBookmarks queries the bookmarks table to retrieve some sample data.
func queryBookmarks(r *sqlx.DB, profileSource, profileName string) ([]*geckoBookmark, error) {
	q := "SELECT DISTINCT fk, parent, title FROM moz_bookmarks WHERE type=1 AND title IS NOT NULL"
	var bs []*geckoBookmark

	err := r.Select(&bs, q)
	if err != nil {
		return nil, fmt.Errorf("failed to query bookmarks: %w", err)
	}

	parseGeckoBookmark := func(gb *geckoBookmark) error {
		gb.URL, err = processURLs(r, gb.FK)
		if err != nil {
			return err
		}

		if gb.URL == "" {
			return nil
		}

		tags, err := processTags(r, gb.FK)
		if err != nil {
			return err
		}

		gb.Tags = bookmark.ParseTags(profileSource + "-" + profileName + "," + tags)

		return nil
	}

	for _, b := range bs {
		if err := parseGeckoBookmark(b); err != nil {
			return nil, err
		}
	}

	return bs, nil
}

func handleDBError(w io.Writer, prof string, err error) {
	slog.Error("opening database for profile", "profile", prof, "err", err)
	if errors.Is(err, ErrBrowserIsOpen) {
		fmt.Fprintf(w, "database is locked, maybe browser is open?\n")
		return
	}
	fmt.Fprintf(w, "err opening database for profile %q: %v\n", prof, err)
}

func importBookmarks(prof *browser.Profile, gmarks []*geckoBookmark) int {
	skipped := 0
	profileColor := ansi.Random()

	for _, gb := range gmarks {
		if gb.URL == "" {
			continue
		}
		b := bookmark.New()
		b.Title = gb.Title
		b.URL = gb.URL
		b.Tags = gb.Tags
		b.IsActive = true
		b.Meta.Origin = profileColor.Sprint(prof.Name)
		b.Meta.Source = ansi.Red.Sprint(strings.ToLower(prof.Source))

		if isDuplicate(prof.Bookmarks, b.URL) {
			skipped++
			continue
		}
		prof.Bookmarks = append(prof.Bookmarks, b)
	}
	return skipped
}

func isDuplicate(existing []*bookmark.Bookmark, url string) bool {
	for _, b := range existing {
		if b.URL == url {
			return true
		}
	}
	return false
}

// processTags processes the tags for a single bookmark.
func processTags(r *sqlx.DB, fk int) (string, error) {
	var (
		tagIDs []int
		tags   []string
	)
	// fetch all parent tag ids in a single query
	err := r.Select(&tagIDs, "SELECT parent FROM moz_bookmarks WHERE fk=? AND title IS NULL", fk)
	if err != nil {
		return "", fmt.Errorf("failed to query tags: %w", err)
	}

	if len(tagIDs) == 0 {
		return "", nil
	}
	// fetch all tag titles in a single query using in clause
	query, args, err := sqlx.In("SELECT title FROM moz_bookmarks WHERE id IN (?)", tagIDs)
	if err != nil {
		return "", fmt.Errorf("failed to build IN query: %w", err)
	}

	query = r.Rebind(query)

	err = r.Select(&tags, query, args...)
	if err != nil {
		return "", fmt.Errorf("failed to query tag titles: %w", err)
	}

	if len(tags) == 0 {
		return "", nil
	}

	return strings.Join(tags, ","), nil
}

func processURLs(r *sqlx.DB, fk int) (string, error) {
	var url string

	rows, err := r.Query("SELECT url FROM moz_places where id=?", fk)
	if err != nil {
		return url, fmt.Errorf("failed to query places: %w", err)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			slog.Error("closing rows", "err", err)
		}
	}()

	for rows.Next() {
		if err := rows.Scan(&url); err != nil {
			return url, fmt.Errorf("failed to scan url row: %w", err)
		}

		if isNonGenericURL(url) {
			return "", nil
		}
	}

	if err := rows.Err(); err != nil {
		return url, fmt.Errorf("rows iteration error: %w", err)
	}

	return url, nil
}

func profileExtractor(l *slog.Logger, p string) (map[string]string, error) {
	log := l.With("stage", "profile-extractor")

	log.Debug("reading browser profiles configuration")

	inidata, err := ini.Load(p)
	if err != nil {
		log.Error("failed to load profiles configuration", "error", err)
		return nil, fmt.Errorf("load profiles configuration: %w", err)
	}

	result := make(map[string]string)

	for _, sec := range inidata.Sections() {
		if !strings.HasPrefix(sec.Name(), "Profile") {
			continue
		}

		name := sec.Key("Name").String()
		path := sec.Key("Path").String()

		if name == "" || path == "" {
			log.Warn("skipping incomplete profile entry",
				"section", sec.Name(),
				"has_name", name != "",
				"has_path", path != "",
			)
			continue
		}

		result[name] = path
	}

	log.Debug("browser profiles discovered", "count", len(result))

	return result, nil
}

func profileProcessor(ctx context.Context, l *slog.Logger, p *browser.Profile) error {
	log := l.With("profile", p.Name)

	log.Debug("processing browser profile")

	path := files.ExpandHomeDir(p.Path)
	if err := files.ExistsErr(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Debug("profile database not found")
		} else {
			log.Error("profile database path check failed", "error", err)
		}

		return fmt.Errorf("%w: %q", err, path)
	}

	log.Debug("opening profile database")

	r, err := openSQLite(ctx, log, p.Name, path)
	if err != nil {
		log.Error("failed to open profile database", "error", err)
		handleDBError(os.Stdout, p.Name, err)
		return err
	}

	defer func() {
		if r == nil {
			return
		}

		if err = r.Close(); err != nil {
			log.Warn("failed to close profile database", "error", err)
			return
		}

		log.Debug("profile database closed")
	}()

	gmarks, err := queryBookmarks(r, strings.ToLower(p.Source), p.Name)
	if err != nil {
		log.Error("failed to query profile bookmarks", "error", err)
		fmt.Fprintf(os.Stdout, "error querying bookmarks for profile %q: %v\n", p.Name, err)
		return err
	}

	log.Debug("profile bookmarks queried", "count", len(gmarks))

	skipped := importBookmarks(p, gmarks)
	imported := len(p.Bookmarks) - skipped

	log.Debug("profile bookmarks extracted",
		"imported", imported,
		"skipped", skipped,
	)

	return nil
}
