package formatter

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	menu "github.com/mateconpizza/go-fzf"

	"github.com/mateconpizza/gm/pkg/bookmark"
)

var (
	ErrUnknownFormatter = errors.New("unknown formatter")
	ErrInvalidFormat    = errors.New("invalid format")
)

type Format string

const (
	DefaultMenu Format = "oneline"
	Default     Format = "default"

	Brief     Format = "brief"
	Card      Format = "card"
	Compact   Format = "compact"
	Flow      Format = "flow"
	Label     Format = "label"
	Lean      Format = "lean"
	Mini      Format = "mini"
	Minimal   Format = "minimal"
	Multiline Format = "multiline"
	Oneline   Format = DefaultMenu
	bar       Format = "bar"
	Frame     Format = "frame"

	ArchiveURL     Format = "archiveURL"
	Parameters     Format = "parameters"
	HTTPStatusCode Format = "statusCode"
	Notes          Format = "notes"
	OnelineImport  Format = "onelineImport"
)

func (f Format) String() string { return string(f) }

// Func formats a bookmark for console output.
type Func func(Console, *bookmark.Bookmark) string

// Formatter defines a bookmark formatting function and optional transform.
type Formatter struct {
	Name   Format
	Render Func
	Menu   MenuConfig
	Hidden bool
}

type Placeholder string

func (p Placeholder) String() string { return string(p) }

// Single returns the placeholder for the current item.
func (p Placeholder) Single() string { return strings.ReplaceAll(string(p), "+", "") }

// Multi returns the placeholder modified for fzf multi-selection.
func (p Placeholder) Multi() string {
	s := string(p)
	if strings.Contains(s, "{+") {
		return s
	}
	return strings.Replace(s, "{", "{+", 1)
}

type MenuConfig struct {
	// Placeholder defines the fzf field expression used to reference
	// the selected item(s) in preview commands and keybindings.
	// Examples: "{1}", "{+1}", "{2}".
	placeholder Placeholder

	// Opts contains additional menu options applied when building
	// the FZF menu. These typically control rendering behavior
	// (e.g., column projection, layout, preview settings).
	Opts []menu.Option
}

func (m MenuConfig) Placeholder() Placeholder { return m.placeholder }

var Formatters = map[Format]Formatter{
	Brief: {
		Name:   Brief,
		Render: BriefFunc,
		Menu: MenuConfig{
			placeholder: "{2}",
			Opts:        []menu.Option{menu.WithNth("3..")},
		},
	},

	Flow: {
		Name:   Flow,
		Render: FlowFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
		},
	},

	Oneline: {
		Name:   Oneline,
		Render: OnelineFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithNth("2..")},
		},
	},

	Multiline: {
		Name:   Multiline,
		Render: MultilineFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithMultilineView()},
		},
	},

	bar: {
		Name:   bar,
		Render: BarFunc,
		Menu: MenuConfig{
			placeholder: "{2}",
			Opts:        []menu.Option{menu.WithNth("3..")},
		},
	},

	Frame: {
		Name:   Frame,
		Render: FrameFunc,
		Menu: MenuConfig{
			placeholder: "{2}",
			Opts:        []menu.Option{menu.WithNth("3.."), menu.WithMultilineView()},
		},
		Hidden: true,
	},

	Default: {
		Name:   Default,
		Render: FrameFunc,
		Menu: MenuConfig{
			placeholder: "{2}",
			Opts:        []menu.Option{menu.WithNth("3.."), menu.WithMultilineView()},
		},
	},

	Parameters: {
		Name:   Parameters,
		Render: ParametersFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithNth("3..")},
		},
		Hidden: true,
	},

	Card: {
		Name:   Card,
		Render: CardLiteFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithNth("2.."), menu.WithMultilineView()},
		},
	},

	Mini: {
		Name:   Mini,
		Render: MiniFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithNth("2..")},
		},
	},

	Minimal: {
		Name:   Minimal,
		Render: MinimalFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithNth("2..")},
		},
	},

	ArchiveURL: {
		Name:   ArchiveURL,
		Render: ArchiveURLFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithNth("2..")},
		},
		Hidden: true,
	},

	HTTPStatusCode: {
		Name:   HTTPStatusCode,
		Render: StatusCodeFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithNth("2..")},
		},
		Hidden: true,
	},

	Notes: {
		Name:   Notes,
		Render: NotesFunc,
		Menu: MenuConfig{
			placeholder: "{1}",
			Opts:        []menu.Option{menu.WithMultilineView()},
		},
	},

	OnelineImport: {
		Name:   OnelineImport,
		Render: OnelineImportFunc,
		Menu:   MenuConfig{},
		Hidden: true,
	},
}

var ValidFormats = func() []string {
	keys := make([]string, 0, len(Formatters))
	for k, v := range Formatters {
		if !v.Hidden {
			keys = append(keys, string(k))
		}
	}
	slices.Sort(keys)
	return keys
}

func New(name Format) (Formatter, error) {
	if name == "" {
		return Formatters[DefaultMenu], nil
	}

	if f, ok := Formatters[name]; ok {
		return f, nil
	}
	return Formatter{}, fmt.Errorf("%w: %q (use: %s)", ErrUnknownFormatter, name, strings.Join(ValidFormats(), ", "))
}

func RegisterFormatter(name string, f Formatter) {
	Formatters[Format(name)] = f
}

// DefaultMenuFmt returns the default menu formatter: oneline.
func DefaultMenuFmt() Formatter { return Formatters[DefaultMenu] }

// DefaultFmt returns the default formatter: frame.
func DefaultFmt() Formatter { return Formatters[Default] }

func Lookup(name Format) (Formatter, bool) {
	f, ok := Formatters[name]
	return f, ok
}
