// Package editor provides strategies for editing bookmarks through temporary files.
package editor

import (
	"context"
	"log/slog"
	"maps"

	"github.com/mateconpizza/gm/pkg/bookmark"
)

var formatAliases = map[string][]string{
	"json":     {"json", "j", "J"},
	"yaml":     {"yaml", "y", "Y"},
	"bookmark": {"bookmark", "book", "b", "B"},
	"notes":    {"notes", "markdown", "m", "M", "mark", "n", "N"},
}

// FormatAliases returns each sort's canonical name and its aliases.
func FormatAliases() map[string][]string { return maps.Clone(formatAliases) }

type (
	EditStrategy interface {
		// Builds the buffer shown in the editor
		BuildBuffer(b *bookmark.Bookmark, idx, total int) ([]byte, error)

		// Parses buffer back into a bookmark
		ParseBuffer(ctx context.Context, l *slog.Logger, buf []byte, old *bookmark.Bookmark) (*bookmark.Bookmark, error)

		// Compares old/new for diff display
		Diff(d Differ, old, fresh *bookmark.Bookmark) string

		// Strategy type
		FileType() string
	}

	Differ interface {
		Added(s string) string
		Deleted(s string) string
		Muted(s string) string
	}
)
