package editor

import (
	"bytes"
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/mateconpizza/gm/internal/sys/terminal"
	"github.com/mateconpizza/gm/internal/ui/frame"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

var _ EditStrategy = (*NotesStrategy)(nil)

type NotesStrategy struct {
	sectionMarker string
	dbName        string
}

// NewNotesStrategy notes strategy.
//
//	<!-- ------------------
//	[ID] Title
//	Tags:
//	URL:
//	Database:
//	<!-- --- label ------->
//	Notes
func NewNotesStrategy() *NotesStrategy { return &NotesStrategy{} }

func (ns *NotesStrategy) WithRepoName(s string) *NotesStrategy {
	ns.dbName = s
	return ns
}

func (ns *NotesStrategy) BuildBuffer(b *bookmark.Bookmark, idx, total int) ([]byte, error) {
	var (
		bd      = frame.NewBorders("<!-- ", " ", "<!-", "-->")
		f       = frame.New(frame.WithFrameBorder(bd))
		padding = 10
		width   = terminal.NewSize().MinWidth()
	)

	// content
	separator := txt.SpanCenter(width-len(bd.Header), "", "-")
	idTitle := "[" + strconv.Itoa(b.ID) + "] " + txt.Shorten(b.Title, width-len(bd.Row)-padding)
	urlLine := txt.Shorten(b.URL, width-len(bd.Row)-padding-6)
	headerFooter := txt.SpanCenter(width-len(bd.Header)-len(bd.Footer), " notes ", "-")

	ns.sectionMarker = strings.TrimSpace(bd.Header) + txt.NBSP

	bullet := func(header, val string) string {
		return txt.PaddedLineWithWidth(header+":", val, 11)
	}

	return f.
		Headerln(separator).                              // <!-- ------------------
		Rowln(idTitle).                                   // [ID] Title
		Rowln(bullet("Tags", txt.TagsWithPound(b.Tags))). // Tags:
		Rowln(bullet("URL", urlLine)).                    // URL:
		Rowln(bullet("Database", ns.dbName)).             // Database:
		Text(ns.sectionMarker + headerFooter).Footerln(). // <!-- --- label ------->
		Text(b.Notes).                                    // Notes
		Bytes(), nil
}

func (ns *NotesStrategy) ParseBuffer(ctx context.Context, l *slog.Logger, buf []byte, old *bookmark.Bookmark) (*bookmark.Bookmark, error) {
	log := l.With("stage", "parse-buffer", "strategy", "notes", "id", old.ID)

	editedNotes := txt.ExtractBlockBytesRaw(buf, ns.sectionMarker, "")
	if bytes.Equal([]byte(old.Notes), editedNotes) {
		log.Debug("buffer unchanged")
		return nil, ErrBufferUnchanged
	}

	if len(editedNotes) == 0 {
		log.Debug("notes cleared", "old_bytes", len(old.Notes))
	}

	clone := old.Copy()
	clone.Notes = string(editedNotes)
	log.Debug("notes parsed", "old_bytes", len(old.Notes), "new_bytes", len(editedNotes))

	return clone, nil
}

func (ns *NotesStrategy) Diff(d Differ, old, fresh *bookmark.Bookmark) string {
	diff := txt.DiffContext([]byte(old.Notes), []byte(fresh.Notes), 3)
	return txt.DiffColorize(d, diff)
}

func (ns *NotesStrategy) FileType() string { return "md" }
