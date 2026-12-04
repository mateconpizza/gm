package terminal

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	prompt "github.com/c-bata/go-prompt"
	"golang.org/x/term"
)

var (
	ErrActionAborted = errors.New("action aborted")
	ErrOptNotFound   = errors.New("option not found")
)

// defaultInterruptFn is the default interrupt function for the terminal.
func defaultInterruptFn(err error) { slog.Debug("InterruptFn not set") }

type (
	// pagerRunFunc handles running external pagers (like less) for long text output.
	pagerRunFunc func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error

	// isTerminalFunc checks if a given file descriptor points to an interactive terminal.
	isTerminalFunc func(fd int) bool

	// ReadPasswordFunc securely reads input from a file descriptor without echoing characters.
	ReadPasswordFunc func(fd int) ([]byte, error)

	// ChoicesFmt renders the options part of a prompt, brackets included.
	ChoicesFmt func(cz *Colorizer, opts []string, def string) string

	// TermOptFn configures terminal settings using the functional options pattern.
	TermOptFn func(*Options)
)

// Options represents the options for the terminal.
type Options struct {
	interruptFn      func(error) // interruptFn handles cancellation (Ctrl-C, ESC, etc.)
	inputRetries     int         // inputRetries specifies the maximum number of retries allowed for user input
	state            *State      // state manages persistent session or terminal state
	colorizer        *Colorizer  // colorizer styles terminal output with colors
	cancelationError error       // cancelationError stores the specific error returned upon user cancellation
	force            bool        // force is a flag to force the terminal to run in non-interactive mode isTerminal

	pagerFunc    pagerRunFunc
	isTerminal   isTerminalFunc
	readPassword ReadPasswordFunc
	choicesFmt   ChoicesFmt

	reader io.Reader
	writer io.Writer
	logger *slog.Logger
	pager  bool
}

// Term is a struct that represents a terminal.
type Term struct {
	Options

	mu       sync.Mutex
	br       *bufio.Reader
	cancelFn context.CancelFunc
	size     *TermSize
}

// New returns a new terminal with the provided options.
func New(opts ...TermOptFn) *Term {
	t := &Term{
		Options: Options{
			reader:           os.Stdin,
			writer:           os.Stdout,
			isTerminal:       term.IsTerminal,
			readPassword:     term.ReadPassword,
			state:            NewState(),
			pagerFunc:        defaultPagerRun,
			inputRetries:     3,
			colorizer:        defaultColorizer,
			cancelationError: ErrActionAborted,
			choicesFmt:       ChoicesInlineBracketedFmt,
			logger:           slog.Default(),
		},
		size: NewSize(),
	}

	for _, opt := range opts {
		opt(&t.Options)
	}

	t.logger = t.logger.With("cmp", "terminal")
	t.state = t.state.WithLogger(t.logger)
	t.size.logger = t.logger

	// Set default interrupt handler if not provided
	if t.interruptFn == nil {
		t.interruptFn = defaultInterruptFn
	}

	t.br = bufio.NewReader(t.reader)

	return t
}

func WithColorizer(c *Colorizer) TermOptFn     { return func(o *Options) { o.colorizer = c } }
func WithInterruptFn(fn func(error)) TermOptFn { return func(o *Options) { o.interruptFn = fn } }
func WithMaxRetries(n int) TermOptFn           { return func(o *Options) { o.inputRetries = n } }
func WithReader(r io.Reader) TermOptFn         { return func(o *Options) { o.reader = r } }
func WithTermState(s *State) TermOptFn         { return func(o *Options) { o.state = s } }
func WithWriter(w io.Writer) TermOptFn         { return func(o *Options) { o.writer = w } }
func WithForce(force bool) TermOptFn           { return func(o *Options) { o.force = force } }
func WithCancelationError(err error) TermOptFn { return func(o *Options) { o.cancelationError = err } }
func WithLogger(l *slog.Logger) TermOptFn      { return func(o *Options) { o.logger = l } }
func WithPager(b bool) TermOptFn               { return func(o *Options) { o.pager = b } }

// WithChoicesFmt sets how options are rendered in choice prompts.
func WithChoicesFmt(f ChoicesFmt) TermOptFn {
	return func(o *Options) { o.choicesFmt = f }
}

func WithReadPassword(f ReadPasswordFunc) TermOptFn {
	return func(o *Options) { o.readPassword = f }
}

// SetReader sets the reader for the terminal.
func (t *Term) SetReader(r io.Reader) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reader = r
	t.br = bufio.NewReader(r)
}

func (t *Term) SetWriter(w io.Writer)       { t.writer = w }
func (t *Term) Writer() io.Writer           { return t.writer }
func (t *Term) SetChoicesFmt(fn ChoicesFmt) { t.choicesFmt = fn }
func (t *Term) SetLogger(l *slog.Logger) {
	if l != nil {
		t.logger = l.With("cmp", "terminal")
		t.state = t.state.WithLogger(l)
	}
}

// Input get the Input data from the user and return it.
func (t *Term) Input(p string) string {
	o, restore := prepareInputState(t)
	defer restore()

	s := prompt.Input(p, completerDummy(), o...)

	return s
}

func (t *Term) InputPassword(ctx context.Context) (string, error) {
	log := t.logger.With("stage", "input-password")

	if err := ctx.Err(); err != nil {
		log.Debug("context already canceled before reading password", "error", err)
		return "", err
	}

	fd := int(os.Stdin.Fd())

	// if not a terminal (piped or test), read plain input
	if !t.isTerminal(fd) {
		log.Debug("stdin is not a terminal, reading plain input")
		password, err := t.currentReader().ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			log.Error("failed to read plain password string", "error", err)
			return "", fmt.Errorf("reading password: %w", err)
		}
		return strings.TrimSuffix(password, "\n"), nil
	}

	// Save and restore terminal state
	if err := t.saveTermState(); err != nil {
		log.Error("failed to save terminal state", "error", err)
		return "", err
	}
	defer func() {
		if err := t.restoreTermState(); err != nil {
			log.Warn("failed to restore terminal state", "error", err)
		}
	}()

	// channel to receive password result
	type passwordResult struct {
		password string
		err      error
	}
	resultChan := make(chan passwordResult, 1)

	go func() {
		log.Debug("starting secure password prompt reader")
		p, err := t.readPassword(fd)
		resultChan <- passwordResult{password: string(p), err: err}
	}()

	select {
	case <-ctx.Done():
		log.Warn("password input canceled by context", "cause", ctx.Err())
		return "", t.cancelationError
	case result := <-resultChan:
		if result.err != nil {
			log.Error("failed to read secure password", "error", result.err)
			return "", fmt.Errorf("reading password: %w", result.err)
		}
		log.Debug("password successfully read")
		return result.password, nil
	}
}

// Prompt get the input data from the user and return it.
func (t *Term) Prompt(ctx context.Context, p string) (string, error) {
	br := t.currentReader()
	fmt.Fprint(t.writer, p)

	type inputResult struct {
		input string
		err   error
	}

	resultChan := make(chan inputResult, 1)

	go func() {
		userInput, err := br.ReadString('\n')
		resultChan <- inputResult{input: userInput, err: err}
	}()

	select {
	case <-ctx.Done():
		return "", t.cancelationError
	case result := <-resultChan:
		if result.err != nil {
			return "", result.err
		}
		return strings.TrimSpace(result.input), nil
	}
}

// PromptWithSuggestions prompts the user for input with suggestions based on
// the provided items.
func (t *Term) PromptWithSuggestions(p string, items []string) string {
	return inputWithSuggestions(t, p, items)
}

// PromptWithFuzzySuggestions prompts the user for input with fuzzy suggestions.
func (t *Term) PromptWithFuzzySuggestions(p string, items []string) string {
	return inputWithFuzzySuggestions(t, p, items)
}

// ChooseTags prompts the user for input with suggestions based on
// the provided tags.
func (t *Term) ChooseTags(ctx context.Context, p string, items map[string]int) (string, error) {
	return inputWithTags(ctx, t, p, items)
}

// Confirm prompts the user with a question and options.
func (t *Term) Confirm(ctx context.Context, q, def string) bool {
	err := t.ConfirmErr(ctx, q, def)
	if err != nil {
		t.logger.Debug("terminal confirm", "err", err)
	}

	return err == nil
}

// ConfirmErr prompts the user with a question and options.
func (t *Term) ConfirmErr(ctx context.Context, q, def string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	log := t.logger.With("stage", "confirm", "question", q)

	def = strings.ToLower(def)

	if t.force {
		log.Debug("force enabled, auto-confirming", "def", def)
		return nil
	}

	if len(def) > 1 {
		def = def[:1] // "yes" -> "y"
	}

	opts := []string{"y", "n"}
	if !slices.Contains(opts, def) {
		log.Debug("invalid default, falling back to 'n'", "def", def)
		def = "n"
	}

	log.Debug("prompting", "default", def)

	chosen, err := t.promptWithChoicesErr(ctx, q, opts, def)
	if err != nil {
		return err
	}

	if chosen != "y" {
		log.Debug("declined", "chosen", chosen)
		return t.cancelationError
	}

	log.Debug("confirmed")

	return nil
}

// Choose prompts the user to enter one of the given options.
func (t *Term) Choose(ctx context.Context, q string, opts []string, def string) (string, error) {
	log := t.logger.With("stage", "choose", "question", q)

	// the default can be a full option or a unique prefix ("b" -> "badges")
	if def != "" {
		full, ok := resolveOption(strings.ToLower(def), opts)
		if !ok {
			return "", fmt.Errorf("%q %w in [%s]", def, ErrOptNotFound, strings.Join(opts, ","))
		}
		if full != def {
			log.Debug("default resolved", "input", def, "resolved", full)
		}
		def = full
	}

	opts = uniqueOptions(opts)

	if t.force {
		log.Debug("force enabled, using default", "def", def)
		return def, nil
	}

	log.Debug("prompting", "options", opts, "default", def)

	return t.promptWithChoicesErr(ctx, q, opts, def)
}

// WaitForEnter displays a prompt and waits for the user to press ENTER.
func (t *Term) WaitForEnter(ctx context.Context, msg string) error { return WaitForEnter(ctx, msg) }

// ClearLine deletes n lines in the console.
func (t *Term) ClearLine(n int) {
	log := t.logger.With("stage", "clear-line", "lines", n)

	if !t.isInteractiveTerminal(n) {
		log.Warn("skipping line clearing", "error", ErrNotInteractive)
		return
	}

	ClearLine(t.writer, n)
}

// ReplaceLines deletes n lines in the console and prints the given string.
func (t *Term) ReplaceLines(n int, s string) {
	log := t.logger.With("stage", "replace-lines", "lines", n)

	if !t.isInteractiveTerminal(n) {
		log.Warn("skipping line replacement", "error", ErrNotInteractive)
		return
	}

	log.Debug("replacing terminal lines")
	ReplaceLines(t.writer, n, s)
}

func (t *Term) ReplaceLine(s string) {
	fmt.Fprintf(t.writer, "\r\033[2K%s", s)
}

// ClearChars deletes n characters in the console.
func (t *Term) ClearChars(n int) {
	log := t.logger.With("stage", "clear-chars", "count", n)

	if !t.isInteractiveTerminal(n) {
		log.Warn("skipping character clearing", "error", ErrNotInteractive)
		return
	}

	log.Debug("clearing terminal characters")
	ClearChars(t.writer, n)
}

// Clear clears the terminal.
func (t *Term) Clear() {
	log := t.logger.With("stage", "clear")

	if !t.isInteractiveTerminal(1) {
		log.Warn("skipping terminal clear", "error", ErrNotInteractive)
		return
	}

	log.Debug("clearing terminal")
	clearTerminal(t.writer)
}

// SetInterruptFn sets the interrupt function for the terminal, canceling the
// interrupt handler if it is already set.
//
// If fn is nil, the interrupt handler is disabled.
func (t *Term) SetInterruptFn(fn func(error)) {
	// FIX: remove
	t.logger.Info("setting interrupt function")
	t.interruptFn = fn
}

// InterruptFn returns current interruptFn.
func (t *Term) InterruptFn() func(error) { return t.interruptFn }

// CancelInterruptHandler cancels the interrupt handler.
func (t *Term) CancelInterruptHandler() {
	if t.cancelFn != nil {
		slog.Warn("cancelling interrupt handler")
		t.cancelFn()
	}
}

// StdinPiped returns true if the terminal input is piped.
func (t *Term) StdinPiped() bool {
	if file, ok := t.reader.(*os.File); ok {
		fileInfo, _ := file.Stat()
		return (fileInfo.Mode() & os.ModeCharDevice) == 0
	}

	// If reader is not an *os.File, assume it's piped (e.g., bytes.Buffer,
	// strings.Reader)
	return true
}

// StdoutPiped reports whether stdout is redirected or piped.
func (t *Term) StdoutPiped() bool {
	if file, ok := t.writer.(*os.File); ok {
		fileInfo, _ := file.Stat()
		return (fileInfo.Mode() & os.ModeCharDevice) == 0
	}

	// If writer is not an *os.File, assume it's redirected (e.g., bytes.Buffer).
	return true
}

func (t *Term) IsPiped() bool { return t.StdinPiped() || t.StdoutPiped() }

// HideCursor hides cursor.
func (t *Term) HideCursor() error {
	_, err := fmt.Fprint(t.writer, cursorHide)
	return err
}

// ShowCursor unhide cursor.
func (t *Term) ShowCursor() error {
	_, err := fmt.Fprint(t.writer, cursorShow)
	return err
}

func (t *Term) Height() int   { return t.size.height }
func (t *Term) Width() int    { return t.size.width }
func (t *Term) MaxWidth() int { return t.size.maxWidth }
func (t *Term) MinWidth() int { return t.size.minWidth }

// Print writes content to the terminal, paginating if the output
// exceeds the terminal height.
func (t *Term) Print(ctx context.Context, content string) error {
	// FIX: stream output to the pager instead of buffering the entire content in
	// memory.
	if err := ctx.Err(); err != nil {
		return err
	}
	if t.pager && t.needsPager(content) {
		return t.paginate(ctx, content)
	}
	_, err := fmt.Fprint(t.writer, content)
	return err
}

// currentReader returns the active buffered reader under a short lock.
func (t *Term) currentReader() *bufio.Reader {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.br
}

// promptWithChoicesErr prompts the user to enter one of the given options.
func (t *Term) promptWithChoicesErr(ctx context.Context, q string, opts []string, def string) (string, error) {
	p := buildPrompt(q, t.choicesFmt(t.colorizer, opts, def))

	return getUserInputWithAttempts(ctx, &PromptInput{
		reader:           t.currentReader(),
		writer:           t.writer,
		prompt:           p,
		options:          opts, // raw options, used for matching
		def:              def,
		maxRetries:       t.inputRetries,
		colorizer:        t.colorizer,
		cancelationError: t.cancelationError,
		logger:           t.logger,
	})
}

// isInteractiveTerminal checks if the input is valid and the terminal is
// interactive.
func (t *Term) isInteractiveTerminal(n int) bool {
	if n <= 0 {
		return false
	}

	// check if the term's reader is an *os.file and is a terminal
	file, ok := t.reader.(*os.File)

	return ok && term.IsTerminal(int(file.Fd()))
}

// needsPager returns true if content exceeds the terminal height.
func (t *Term) needsPager(content string) bool {
	file, ok := t.writer.(*os.File)
	if !ok {
		return false
	}
	if !term.IsTerminal(int(file.Fd())) {
		return false
	}
	return strings.Count(content, "\n") >= t.Height()
}

// paginate pipes content through $PAGER (default: less).
func (t *Term) paginate(ctx context.Context, content string) error {
	pager, ok := os.LookupEnv("PAGER")

	// user explicitly disabled paging
	if ok && pager == "" {
		_, err := fmt.Fprint(t.writer, content)
		return err
	}

	// unset case
	if pager == "" {
		pager = "less -RFX"
	}

	args := strings.Fields(pager)
	if len(args) == 0 {
		_, err := fmt.Fprint(t.writer, content)
		return err
	}

	run := func() error {
		return t.pagerFunc(ctx, args, strings.NewReader(content), os.Stdout, os.Stderr)
	}

	if err := t.withRestoredTerminal(run); err != nil {
		_, err = fmt.Fprint(t.writer, content)
		return err
	}
	return nil
}

// withRestoredTerminal saves the terminal state, runs fn, then restores it
// regardless of how fn exits. Safe to call even if stdin is not a terminal.
func (t *Term) withRestoredTerminal(fn func() error) error {
	log := t.logger.With("stage", "with-restored-terminal")

	if !t.isTerminal(int(os.Stdin.Fd())) {
		log.Debug("not a terminal, skipping state restoration")
		return fn()
	}

	if err := t.state.Save(); err != nil {
		return fn()
	}

	defer func() {
		if err := t.state.Restore(); err != nil {
			log.Debug("failed to restore terminal state", "error", err)
		}
	}()

	return fn()
}

func (t *Term) saveTermState() error {
	log := t.logger.With("stage", "save-term-state")
	if !t.isTerminal(int(os.Stdin.Fd())) {
		log.Debug("not a terminal, skipping state save")
		return nil
	}
	return t.state.Save()
}

func (t *Term) restoreTermState() error {
	log := t.logger.With("stage", "restore-term-state")
	if !t.isTerminal(int(os.Stdin.Fd())) {
		log.Debug("not a terminal, skipping state restoration")
		return nil
	}
	return t.state.Restore()
}

func defaultPagerRun(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}
