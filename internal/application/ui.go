package application

import (
	"fmt"

	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/frame"
)

type UI struct {
	FormatMode string              `json:"format"                  yaml:"format"`
	GlyphMode  formatter.GlyphMode `json:"glyphs"                  yaml:"glyphs"`
	Custom     *formatter.Glyphs   `json:"custom_glyphs,omitempty" yaml:"custom_glyphs,omitempty"`
	Border     *Border             `json:"border"                  yaml:"border"`

	formatter formatter.Formatter
	glyphs    *formatter.Glyphs
}

func NewUI() *UI {
	fm, _ := formatter.New(formatter.Format(OutputFormat))
	return &UI{
		FormatMode: OutputFormat,
		GlyphMode:  formatter.GlyphDefault,
		Border: &Border{
			Type:  frame.BorderDefault,
			Color: "dim",
		},
		formatter: fm,
		glyphs:    formatter.NewGlyphs(formatter.GlyphDefault, nil),
	}
}

func (u *UI) Format() string                     { return u.FormatMode }
func (u *UI) Formatter() formatter.Formatter     { return u.formatter }
func (u *UI) SetFormatter(f formatter.Formatter) { u.formatter = f }
func (u *UI) Glyphs() *formatter.Glyphs          { return u.glyphs }
func (u *UI) SetGlyphs(g *formatter.Glyphs)      { u.glyphs = g }

type Border struct {
	Type  frame.Border `json:"type"  yaml:"type"`
	Color string       `json:"color" yaml:"color"`
}

func LoadGlyphs(app *App) error {
	if err := app.UI.GlyphMode.Valid(); err != nil {
		return fmt.Errorf("%w: %q", err, app.UI.GlyphMode)
	}

	app.UI.SetGlyphs(
		formatter.NewGlyphs(
			app.UI.GlyphMode,
			app.UI.Custom,
		),
	)

	return nil
}
