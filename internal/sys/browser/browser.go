// Package browser defines an interface for interacting with web browsers to
// import bookmarks.
package browser

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

var (
	ErrUnsupported = errors.New("browser unsupported")
	ErrNoProfiles  = errors.New("no profiles found")
)

// Browser defines the interface for interacting with web browsers.
type Browser interface {
	Name() string
	String() string
	Engine() string
	SetLogger(l *slog.Logger)
	Profiles(ctx context.Context) ([]*Profile, error)
}

// Reg browser registry.
var Reg Registry

// Registry holds the browsers the app can import from.
type Registry struct{ list []Browser }

func (r *Registry) Add(bs ...Browser) { r.list = append(r.list, bs...) }
func (r *Registry) All() []Browser    { return slices.Clone(r.list) }

type (
	Manager struct {
		profiles  []*Profile
		extractor Extractor
		processor Processor
	}

	Extractor func(l *slog.Logger, path string) (map[string]string, error)
	Processor func(ctx context.Context, l *slog.Logger, p *Profile) error

	MgtOpt func(*Manager)

	// Spec describes a browser: its name and the directories (relative to $HOME,
	// in priority order) where it may keep its profiles.
	Spec struct {
		Name string   // Firefox, Librewolf ...
		Dirs []string // .mozilla, .config/mozilla ...
	}
)

func NewManager(opts ...MgtOpt) *Manager {
	m := &Manager{profiles: make([]*Profile, 0)}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

func (m *Manager) New(name, sysName, path, src, engine string) *Profile {
	return &Profile{
		Name:      name,
		SysName:   sysName,
		Path:      path,
		Source:    src,
		Engine:    engine,
		Bookmarks: make([]*bookmark.Bookmark, 0),
	}
}

func (m *Manager) Register(p *Profile)  { m.profiles = append(m.profiles, p) }
func (m *Manager) Profiles() []*Profile { return m.profiles }
func (m *Manager) Extractor(l *slog.Logger, path string) (map[string]string, error) {
	return m.extractor(l, path)
}

func (m *Manager) Processor(ctx context.Context, l *slog.Logger, p *Profile) error {
	return m.processor(ctx, l, p)
}

func (m *Manager) Lookup(name string) (*Profile, bool) {
	for _, p := range m.profiles {
		if p.Name == name {
			return p, true
		}
	}
	return nil, false
}

func WithExtractor(fn Extractor) MgtOpt { return func(pm *Manager) { pm.extractor = fn } }
func WithProcessor(fn Processor) MgtOpt { return func(pm *Manager) { pm.processor = fn } }

type Profile struct {
	Name      string
	SysName   string
	Path      string
	Source    string
	Engine    string
	Bookmarks []*bookmark.Bookmark
}

func (p *Profile) String() string {
	return p.Name + ansi.Dim.Sprintf(" (%d bookmarks)", len(p.Bookmarks))
}
