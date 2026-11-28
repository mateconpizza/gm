package git

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
)

var (
	ErrGitNoRepos       = errors.New("git: no repos found")
	ErrGitNotTracked    = errors.New("git: repo not tracked")
	ErrGitRepoNameEmpty = errors.New("git: repo name is empty")
	ErrGitTracked       = errors.New("git: repo already tracked")
)

const TrackerFilename = ".tracked.json"

func IsTracked(root, name string) bool {
	if !fileExists(filepath.Join(root, TrackerFilename)) {
		return false
	}

	t := newTracker(root, slog.New(slog.DiscardHandler))
	if err := t.load(); err != nil {
		return false
	}

	return t.contains(name)
}

// Tracker manages a list of tracked repositories stored in a file.
type Tracker struct {
	file   *JSONFile[[]string] // ["main", "work", "org", ... ]
	logger *slog.Logger
}

// newTracker returns a new Tracker for the given root directory.
func newTracker(root string, l *slog.Logger) *Tracker {
	p := filepath.Join(root, TrackerFilename)
	return &Tracker{
		file:   newJSONFile[[]string](p),
		logger: l.With("cmp", "git-tracker", "path", p),
	}
}

// load loads the tracked repositories from the file (if exists).
func (t *Tracker) load() error {
	if !t.file.Exists() {
		t.log().Debug("tracked repositories file not found")
		return nil
	}
	if err := t.file.Read(); err != nil {
		return err
	}
	t.log().Debug("tracked repositories loaded")
	return nil
}

func (t *Tracker) list() []string { return t.file.value }
func (t *Tracker) reset()         { t.file.value = make([]string, 0) }

func (t *Tracker) contains(name string) bool {
	for ext := filepath.Ext(name); ext != ""; ext = filepath.Ext(name) {
		name = name[:len(name)-len(ext)]
	}
	return slices.Contains(t.file.value, name)
}

// write writes the tracked repositories to the file.
func (t *Tracker) write() error {
	slices.Sort(t.file.value)
	t.file.value = slices.Compact(t.file.value)
	if err := t.file.Write(); err != nil {
		return err
	}
	t.log().Debug("tracker file written", "repos", fmt.Sprint(t.file.value))
	return nil
}

// track adds new repositories to the tracker.
func (t *Tracker) track(names ...string) error {
	if len(names) == 0 {
		return ErrGitRepoNameEmpty
	}
	log := t.log().With("stage", "new-track")
	log.Debug("tracking repos", "repos", names, "count", len(names))
	t.file.value = append(t.file.value, names...)
	log.Debug("repos tracked", "count", len(names))
	return nil
}

// untrack removes a repository from the tracker.
func (t *Tracker) untrack(name string) error {
	if name == "" {
		return ErrGitRepoNameEmpty
	}
	if !slices.Contains(t.file.value, name) {
		t.log().Debug("repository not tracked", "name", name)
		return nil
	}
	t.file.value = slices.DeleteFunc(t.file.value, func(r string) bool {
		return r == name
	})
	t.log().Debug("repository removed from tracker", "name", name)
	return nil
}

func (t *Tracker) log() *slog.Logger {
	if t.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return t.logger
}
