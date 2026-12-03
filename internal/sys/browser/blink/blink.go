// Package blink provides functionalities for importing bookmarks from
// Blink-based web browsers like Chromium, Chrome, and Edge.
package blink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	files "github.com/mateconpizza/gofiles"

	"github.com/mateconpizza/gm/internal/sys/browser"
	browserpath "github.com/mateconpizza/gm/internal/sys/browser/paths"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

var ErrBrowserConfigPathNotSet = errors.New("browser config path not set")

const Engine = "blink"

var _ browser.Browser = (*Browser)(nil)

var Specs = []browser.Spec{
	{
		Name: "Brave",
		Dirs: []string{
			".config/BraveSoftware/Brave-Browser",
			browserpath.FlatpakConfig("com.brave.Browser", "BraveSoftware/Brave-Browser"),
		},
	},
	{
		Name: "Vivaldi",
		Dirs: []string{
			".config/vivaldi",
			browserpath.FlatpakConfig("com.vivaldi.Vivaldi", "vivaldi"),
		},
	},
	{
		Name: "Thorium",
		Dirs: []string{".config/thorium"},
	},
	{
		Name: "Google Chrome",
		Dirs: []string{
			".config/google-chrome",
			browserpath.FlatpakConfig("com.google.Chrome", "google-chrome"),
		},
	},
	{
		Name: "Chromium",
		Dirs: []string{
			".config/chromium",
			browserpath.FlatpakConfig("org.chromium.Chromium", "chromium"),
			browserpath.SnapCommon("chromium", "chromium"),
		},
	},
	{
		Name: "Edge",
		Dirs: []string{
			".config/microsoft-edge",
			browserpath.FlatpakConfig("com.microsoft.Edge", "microsoft-edge"),
		},
	},
}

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

// Defaults returns the built-in Gecko browsers.
func Defaults() []browser.Browser {
	bs := make([]browser.Browser, 0, len(Specs))
	for _, s := range Specs {
		bs = append(bs, New(s.Name, s.Dirs...))
	}
	return bs
}

func Custom(name, dir string) *Browser { return New(txt.Capitalize(name), dir) }

func (b *Browser) Name() string             { return b.name }
func (b *Browser) String() string           { return ansi.BrightBlue.Sprint(b.name) }
func (b *Browser) Engine() string           { return Engine }
func (b *Browser) SetLogger(l *slog.Logger) { b.logger = l.With("cmp", "blink") }

func (b *Browser) Profiles(ctx context.Context) ([]*browser.Profile, error) {
	log := b.log().With("stage", "profile-list")

	profilesFilepath, bookmarksFilepath, err := b.resolve()
	if err != nil {
		log.Error("processing-path", "error", err)
		return nil, err
	}

	m := b.manager
	profiles, err := m.Extractor(log, profilesFilepath)
	if err != nil {
		return nil, err
	}

	processed, skipped := 0, 0

	for name, systemName := range profiles {
		profileLog := b.log().With("profile", name)

		if err := ctx.Err(); err != nil {
			log.Debug("profile import canceled",
				"processed", processed,
				"skipped", skipped,
				"error", err,
			)
			return nil, err
		}

		bookmarksPath := fmt.Sprintf(bookmarksFilepath, systemName)
		prof := m.New(name, systemName, files.ExpandHomeDir(bookmarksPath), b.Name(), b.Engine())
		if err := m.Processor(ctx, profileLog, prof); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				log.Debug("profile import canceled",
					"processed", processed,
					"skipped", skipped,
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

// Bookmarks extracts profile system names and user names.
func (b *Browser) Bookmarks(ctx context.Context) ([]*bookmark.Bookmark, error) {
	log := b.log().With("stage", "bookmarks")

	var bs []*bookmark.Bookmark
	for _, p := range b.manager.Profiles() {
		fresh, duplicates := bookmark.DeduplicateURL(bs, p.Bookmarks)
		bs = append(bs, fresh...)

		if len(duplicates) > 0 {
			log.Debug("duplicate bookmarks skipped",
				"profile", p.SysName,
				"count", len(duplicates),
			)
		}
	}

	if len(bs) == 0 {
		return nil, bookmark.ErrBookmarkNotFound
	}

	return bs, nil
}

// resolve returns the profiles and bookmarks locations of the first
// installation directory that exists.
func (b *Browser) resolve() (profiles, bookmarks string, err error) {
	tried := make([]string, 0, len(b.dirs))

	for _, dir := range b.dirs {
		p, err := browserpath.BlinkProfilePath(dir)
		if err != nil {
			return "", "", err
		}
		if files.Exists(p) {
			pp, err := browserpath.BlinkBookmarksPath(dir)
			if err != nil {
				return "", "", err
			}
			return p, pp, nil
		}
		tried = append(tried, p)
	}

	return "", "", fmt.Errorf("%w: %q: looked in: %s", browser.ErrNoProfiles, b.name, strings.Join(tried, ", "))
}

func (b *Browser) log() *slog.Logger {
	if b.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return b.logger
}

// JSONRoot structure of the JSON bookmarks file.
type JSONRoot struct {
	Roots map[string]any `json:"roots"`
}

// JSONProfile structure of the JSON profile file.
//
//	"profile": {
//	    "info_cache": {
//	        "Profile 1": {...},
//	        "Profile 2": {...},
//	        ...
//	    }
//	}
type JSONProfile struct {
	InfoCache map[string]struct {
		Name string `json:"name"`
	} `json:"info_cache"`
}

type JSONData struct {
	Profile JSONProfile `json:"profile"`
}

type blinkBookmark struct {
	title string
	url   string
	tags  []string
}

// Define a function to traverse the bookmark folder.
func traverseBmFolder(children []any, uniqueTag, parentName string, addParentFolderAsTag bool) [][]string {
	var results [][]string

	for _, child := range children {
		childMap, ok := child.(map[string]any)
		if !ok {
			continue
		}
		// Get the name and URL of the bookmark
		name, ok := childMap["name"].(string)
		if !ok {
			name = ""
		}

		url, ok := childMap["url"].(string)
		if !ok {
			url = ""
		}

		// Check if the bookmark is a folder
		typeStr, ok := childMap["type"].(string)
		if !ok || typeStr != "folder" {
			tags := []string{uniqueTag}
			if addParentFolderAsTag {
				tags = append(tags, parentName)
			}

			item := append([]string{name, url}, tags...)
			results = append(results, item)

			continue
		}

		// Recursively traverse the folder
		childrenVal, ok := childMap["children"].([]any)
		if !ok {
			continue
		}

		// Add the unique tag to the folder
		results = append(
			results,
			traverseBmFolder(
				childrenVal,
				uniqueTag,
				name,
				addParentFolderAsTag,
			)...,
		)
	}

	return results
}

// profileExtractor extracts profile system names and user names.
func profileExtractor(log *slog.Logger, profilePath string) (map[string]string, error) {
	log = log.With("stage", "blink-profiles")

	jsonData, err := os.ReadFile(profilePath)
	if err != nil {
		return nil, fmt.Errorf("error reading JSON file: %w", err)
	}

	var data JSONData
	if err := json.Unmarshal(jsonData, &data); err != nil {
		log.Error("failed to decode profile data", "err", err)
		return nil, fmt.Errorf("decode Chromium profiles: %w", err)
	}

	result := make(map[string]string, len(data.Profile.InfoCache))
	for systemName, info := range data.Profile.InfoCache {
		result[info.Name] = systemName
	}

	log.Debug("browser profiles discovered", "count", len(result))

	return result, nil
}

// profileProcessor extracts profile system names and user names.
func profileProcessor(ctx context.Context, l *slog.Logger, prof *browser.Profile) error {
	log := l.With("stage", "process-profile", "profile", prof.Name)

	if err := ctx.Err(); err != nil {
		log.Debug("profile processing canceled", "error", err)
		return err
	}

	if !files.Exists(prof.Path) {
		log.Warn("profile bookmarks file not found, skipping",
			"path", filepath.Base(prof.Path),
		)
		return nil
	}

	log.Debug("loading bookmarks database")

	uniqueTag := strings.ToLower(prof.Source) + "-" + prof.Name
	addParentFolderAsTag := true

	result, err := loadChromeDatabase(
		ctx,
		prof.Path,
		uniqueTag,
		addParentFolderAsTag,
	)
	if err != nil {
		log.Error("failed to load bookmarks database", "error", err)
		fmt.Fprintln(os.Stdout, "Error loading database:", err)
	}

	log.Debug("bookmarks loaded", "count", len(result))

	seen := make(map[string]struct{}, len(prof.Bookmarks)+len(result))
	for _, existing := range prof.Bookmarks {
		if existing != nil {
			seen[existing.URL] = struct{}{}
		}
	}

	imported, duplicates := 0, 0

	profileColor := ansi.Random()

	for _, item := range result {
		if _, exists := seen[item.url]; exists {
			duplicates++
			continue
		}

		b := bookmark.New()
		b.Title = item.title
		b.URL = item.url
		b.Tags = bookmark.ParseTags(strings.Join(item.tags, ","))
		b.Meta.Origin = profileColor.Sprint(prof.Name)
		b.Meta.Source = ansi.Red.Sprint(strings.ToLower(prof.Source))

		seen[b.URL] = struct{}{}
		prof.Bookmarks = append(prof.Bookmarks, b)
		imported++
	}

	log.Debug("profile bookmarks processed",
		"imported", imported,
		"duplicates", duplicates,
		"total", len(prof.Bookmarks),
	)

	return nil
}

// Define the main function to load the Chrome database.
func loadChromeDatabase(ctx context.Context, path, uniqueTag string, addParentFolderAsTag bool) ([]blinkBookmark, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	byteValue, _ := os.ReadFile(path)

	// unmarshal the json data
	var data JSONRoot
	if err := json.Unmarshal(byteValue, &data); err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	// traverse the roots
	results := make([]blinkBookmark, 0)
	roots := data.Roots

	for _, value := range roots {
		if _, ok := value.(string); ok {
			continue
		}

		valueMap, ok := value.(map[string]any)
		if !ok {
			continue
		}

		children, ok := valueMap["children"].([]any)
		if !ok {
			continue
		}

		parentName, ok := valueMap["name"].(string)
		if !ok {
			continue
		}

		for _, item := range traverseBmFolder(children, uniqueTag, parentName, addParentFolderAsTag) {
			c := &blinkBookmark{
				title: item[0],
				url:   item[1],
				tags:  item[2:],
			}
			results = append(results, *c)
		}
	}

	return results, nil
}
