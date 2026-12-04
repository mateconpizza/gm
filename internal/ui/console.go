// Package ui provides console interaction utilities with styled output.
// It wraps terminal operations with colored frames and user prompts.
package ui

import (
	"context"
	"io"
	"log/slog"
	"os"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/locker"
	"github.com/mateconpizza/gm/internal/sys/terminal"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/frame"
	"github.com/mateconpizza/gm/pkg/ansi"
)

type Console struct {
	term    *terminal.Term
	frame   *frame.Frame
	palette *ansi.Palette
	glyphs  *formatter.Glyphs
	writer  io.Writer

	differ *Differ
	color  bool
}

// Option is a function type for configuring Console.
type Option func(*Console)

// NewConsole creates a new Console with the given options.
func NewConsole(opts ...Option) *Console {
	c := &Console{}
	for _, opt := range opts {
		opt(c)
	}

	if c.term == nil {
		c.term = terminal.New()
	}

	if c.frame == nil {
		c.frame = frame.New()
	}

	if c.writer == nil {
		c.writer = os.Stdout
	}

	if c.palette == nil {
		c.palette = ansi.NewPalette(c.color)
	}

	if c.glyphs == nil {
		c.glyphs = formatter.ASCII
	}

	if c.differ == nil {
		c.differ = NewDiffer(&DifferOpts{
			Enabled: c.color,
			Add:     c.palette.BrightGreen.Sprint,
			Del:     c.palette.BrightRed.Sprint,
			Muted:   c.palette.Dim.Sprint,
		})
	}

	return c
}

func NewDefaultConsole(app *application.App, fn func(error)) *Console {
	color := app.Flags.Color
	logger := app.Logger().With("cmp", "console")

	g := app.UI.Glyphs()
	c := NewConsole(
		WithColor(color),
		WithDefaultTerminal(app, fn),
		WithGlyphs(g),
		WithWriter(app.Writer()),
	)

	p := c.Palette()

	borderColor := p.Dim.Sprint
	if style, ok := p.Lookup(app.UI.Border.Color); ok {
		borderColor = style.Sprint
	}

	frameOpts := []frame.OptFn{
		frame.WithColor(borderColor),
	}
	if b, ok := frame.Lookup(app.UI.Border.Type); ok {
		frameOpts = append(frameOpts, frame.WithFrameBorder(b))
	}

	if color {
		p := c.Palette()
		frameOpts = append(frameOpts,
			frame.WithIcons(&frame.Icons{
				Error:    frame.NewIconStyle(g.Error+" ", p.BrightRed.Sprint),
				Warning:  frame.NewIconStyle(g.Warning+" ", p.BrightYellow.Sprint),
				Info:     frame.NewIconStyle(g.Info+" ", p.BrightBlue.Sprint),
				Question: frame.NewIconStyle(g.Question+" ", p.BrightGreen.Sprint),
				Success:  frame.NewIconStyle(g.Success+" ", p.BrightGreen.Sprint),
			}),
		)
	}
	c.frame = frame.New(frameOpts...)

	logger.Debug("console initialized",
		"color", color,
		"border", app.UI.Border,
	)

	return c
}

func WithColor(enabled bool) Option         { return func(c *Console) { c.color = enabled } }
func WithFrame(f *frame.Frame) Option       { return func(c *Console) { c.frame = f } }
func WithTerminal(t *terminal.Term) Option  { return func(c *Console) { c.term = t } }
func WithWriter(w io.Writer) Option         { return func(c *Console) { c.writer = w } }
func WithGlyphs(g *formatter.Glyphs) Option { return func(c *Console) { c.glyphs = g } }

func (c *Console) Term() *terminal.Term                      { return c.term }
func (c *Console) Frame() *frame.Frame                       { return c.frame }
func (c *Console) Palette() *ansi.Palette                    { return c.palette }
func (c *Console) Differ() *Differ                           { return c.differ }
func (c *Console) Glyphs() *formatter.Glyphs                 { return c.glyphs }
func (c *Console) Writer() io.Writer                         { return c.writer }
func (c *Console) IsPiped() bool                             { return c.term.IsPiped() }
func (c *Console) ReplaceLine(s string)                      { c.term.ReplaceLines(1, s) }
func (c *Console) ReplaceLines(n int, s string)              { c.term.ReplaceLines(n, s) }
func (c *Console) SetReader(r io.Reader)                     { c.term.SetReader(r) }
func (c *Console) SetWriter(w io.Writer)                     { c.term.SetWriter(w) }
func (c *Console) SetLogger(l *slog.Logger)                  { c.term.SetLogger(l) }
func (c *Console) Error(s string) *frame.Frame               { return c.frame.Reset().Error(s) }
func (c *Console) Info(s string) *frame.Frame                { return c.frame.Reset().Info(s) }
func (c *Console) Success(s string) *frame.Frame             { return c.frame.Reset().Success(s) }
func (c *Console) Warning(s string) *frame.Frame             { return c.frame.Reset().Warning(s) }
func (c *Console) MaxWidth() int                             { return c.Term().MaxWidth() }
func (c *Console) MinWidth() int                             { return c.Term().MinWidth() }
func (c *Console) Width() int                                { return c.Term().Width() }
func (c *Console) Height() int                               { return c.Term().Height() }
func (c *Console) Print(ctx context.Context, s string) error { return c.Term().Print(ctx, s) }

func WithDefaultTerminal(app *application.App, fn func(error)) Option {
	force := app.Flags.Yes ||
		app.Flags.Force ||
		terminal.StdinPiped() ||
		terminal.StderrPiped()

	p := ansi.NewPalette(app.Flags.Color)

	return WithTerminal(terminal.New(
		terminal.WithWriter(app.Writer()),
		terminal.WithPager(app.Flags.Pager != "never"),
		terminal.WithInterruptFn(fn),
		terminal.WithForce(force),
		terminal.WithCancelationError(application.ErrActionAborted),
		terminal.WithColorizer(&terminal.Colorizer{
			Muted:    func(s string) string { return p.Dim.Sprint(s) },
			Success:  func(s string) string { return p.BrightGreen.Sprint(s) },
			Selected: func(s string) string { return p.BrightYellow.Sprint(s) },
			Error:    func(s string) string { return p.BrightRed.Sprint(s) },
			Hotkey:   func(s string) string { return p.Red.With(p.Bold).Sprint(s) },
			Enabled:  p.Enabled(),
		}),
	))
}

// ConfirmErr prompts the user with a question and options.
func (c *Console) ConfirmErr(ctx context.Context, q, def string) error {
	return c.term.ConfirmErr(ctx, c.frame.Reset().Question(q).StringReset(), def)
}

func (c *Console) Confirm(ctx context.Context, q, def string) bool {
	return c.term.Confirm(ctx, c.frame.Reset().Question(q).StringReset(), def)
}

func (c *Console) ConfirmLimit(ctx context.Context, count, maxItems int, q string, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if force || count < maxItems {
		return nil
	}
	if !c.Confirm(ctx, q+", continue?", "n") {
		return application.ErrActionAborted
	}
	c.ReplaceLine(c.Frame().Midln(q).StringReset())
	return nil
}

func (c *Console) Choose(ctx context.Context, q string, opts []string, def string) (string, error) {
	return c.term.Choose(ctx, c.frame.Reset().Question(q).StringReset(), opts, def)
}

func (c *Console) Input(ctx context.Context, p string) string {
	return c.term.Input(c.frame.Reset().Info(p).StringReset())
}

func (c *Console) InputPassword(ctx context.Context, s string) (string, error) {
	c.frame.Reset().Question(s).Flush()
	return c.term.InputPassword(ctx)
}

func (c *Console) InputPasswordConfirm(ctx context.Context) (string, error) {
	s, err := c.InputPassword(ctx, "Password: ")
	if err != nil {
		return "", err
	}

	if err := c.Print(ctx, "\n"); err != nil {
		return "", err
	}

	s2, err := c.InputPassword(ctx, "Confirm Password: ")
	if err != nil {
		return "", err
	}

	if err := c.Print(ctx, "\n"); err != nil {
		return "", err
	}

	if s != s2 {
		return "", locker.ErrPassphraseMismatch
	}

	return s, nil
}

// Prompt get the input data from the user and return it.
func (c *Console) Prompt(ctx context.Context, p string) (string, error) {
	return c.term.Prompt(ctx, c.frame.Reset().Question(p).StringReset())
}

func (c *Console) PromptWithSuggestions(p string, items []string) string {
	return c.term.PromptWithSuggestions(p, items)
}

func (c *Console) WaitForEnter(ctx context.Context, msg string) error {
	return c.term.WaitForEnter(ctx, msg)
}

// SuccessMesg returns a prettified success message.
func (c *Console) SuccessMesg(a ...any) string {
	success := c.Palette().BrightGreen.Sprint("Successfully ")
	mesg := c.Palette().Italic.Sprint(a...)
	return c.frame.Reset().Success(success + mesg).StringReset()
}

// ErrorMesg returns a prettified error message.
func (c *Console) ErrorMesg(a ...any) string {
	err := c.Palette().BrightRed.Sprint("Error ")
	mesg := c.Palette().Italic.Sprint(a...)
	return c.frame.Reset().Error(err + mesg).StringReset()
}

// WarningMesg returns a prettified warning message.
func (c *Console) WarningMesg(a ...any) string {
	warn := c.Palette().BrightYellow.Sprint("Warning ")
	mesg := c.Palette().Italic.Sprint(a...)
	return c.frame.Reset().Warning(warn + mesg).StringReset()
}

// InfoMesg returns a prettified info message.
func (c *Console) InfoMesg(a ...any) string {
	info := c.Palette().BrightBlue.Sprint("Info ")
	mesg := c.Palette().Italic.Sprint(a...)
	return c.frame.Reset().Info(info + mesg).StringReset()
}

type Differ struct {
	enabled bool

	muted func(a ...any) string
	add   func(a ...any) string
	del   func(a ...any) string
}

type DifferOpts struct {
	Enabled bool

	Muted func(a ...any) string
	Add   func(a ...any) string
	Del   func(a ...any) string
}

func NewDiffer(opts *DifferOpts) *Differ {
	return &Differ{
		enabled: opts.Enabled,
		muted:   opts.Muted,
		add:     opts.Add,
		del:     opts.Del,
	}
}

func (d *Differ) Added(s string) string   { return d.apply(s, d.add) }
func (d *Differ) Deleted(s string) string { return d.apply(s, d.del) }
func (d *Differ) Muted(s string) string   { return d.apply(s, d.muted) }

func (d *Differ) apply(s string, dc func(a ...any) string) string {
	if !d.enabled || dc == nil {
		return s
	}
	return dc(s)
}

type ColorFunc func(a ...any) string

type BannerConfig struct {
	title       string
	titleColor  ColorFunc
	titleGlyph  string
	comment     string
	mutedtColor ColorFunc
	subtitle    string

	frame *frame.Frame
}

func (c *Console) NewBannerBuilder() *BannerConfig {
	return &BannerConfig{
		frame:       c.Frame(),
		titleColor:  c.Palette().BrightYellow.Sprint,
		titleGlyph:  c.Glyphs().Square,
		mutedtColor: c.Palette().Dim.Sprint,
	}
}

func (b *BannerConfig) WithFrame(f *frame.Frame) *BannerConfig {
	b.frame = f
	return b
}

func (b *BannerConfig) WithTitle(s string) *BannerConfig {
	b.title = s
	return b
}

func (b *BannerConfig) WithTitleColor(c ColorFunc) *BannerConfig {
	b.titleColor = c
	return b
}

func (b *BannerConfig) WithTitleGlyph(g string) *BannerConfig {
	b.titleGlyph = g
	return b
}

func (b *BannerConfig) WithSubtitle(s string) *BannerConfig {
	b.subtitle = s
	return b
}

func (b *BannerConfig) WithComment(s string) *BannerConfig {
	b.comment = s
	return b
}

func (b *BannerConfig) Render() *BannerConfig {
	b.Build().Flush()
	return b
}

func (b *BannerConfig) Build() *frame.Frame {
	title := b.titleColor(b.title)
	if b.comment != "" {
		title += b.mutedtColor(b.comment)
	}
	header := func() string {
		return b.titleColor(b.titleGlyph + " ")
	}
	return b.frame.
		CustomFunc(header, title).
		Ln().
		Midln(b.mutedtColor(b.subtitle))
}
