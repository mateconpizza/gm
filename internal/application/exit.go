package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	menu "github.com/mateconpizza/go-fzf"

	"github.com/mateconpizza/gm/internal/sys/cleanup"
	"github.com/mateconpizza/gm/internal/sys/terminal"
)

var (
	ErrActionAborted     = errors.New("action aborted")
	ErrExitFailure       = errors.New("exit failure")
	ErrNotImplementedYet = errors.New("not implemented yet")
)

// Exit codes used by the application.
const (
	// ExitSuccess indicates normal termination.
	ExitSuccess = 0

	// ExitInterrupted is the conventional exit code for Ctrl+C (SIGINT).
	ExitInterrupted = 130

	// ExitFailure indicates a general failure or unhandled error.
	ExitFailure = 1
)

// Exit logs the error and exits the program.
func Exit(err error, l *slog.Logger) {
	log := l.With("op", "exit")

	log.Debug("running cleanup")
	cleanup.Run()

	code := ExitFailure

	switch {
	case err == nil:
		code = ExitSuccess
		log.Debug("exiting successfully", "code", code)

	case errors.Is(err, ErrExitFailure):
		log.Error("exiting with failure", "code", code, "error", err)

	case errors.Is(err, context.Canceled),
		errors.Is(err, ErrActionAborted),
		errors.Is(err, terminal.ErrActionAborted),
		errors.Is(err, menu.ErrActionAborted):
		code = ExitInterrupted
		log.Debug("exiting after user interruption", "code", code)

	default:
		log.Error("application terminated with error", "code", code, "error", err)
		fmt.Fprintf(os.Stderr, "%s: %s\n", Name, err)
	}

	os.Exit(code)
}
