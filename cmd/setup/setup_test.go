package setup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateconpizza/gm/internal/testutil"
	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/db"
)

func TestSuccessfulInitializationWithMainDatabase(t *testing.T) {
	d := testutil.NewDeps(t)
	var buf bytes.Buffer
	d.WithWriter(&buf)

	app, err := d.Application(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = initializeAction(t.Context(), app, d.Console())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	output := buf.String()
	want := "Setup complete"
	if !strings.Contains(output, want) {
		t.Errorf("expected output to contain '%s', got %q", want, output)
	}

	u := app.Info.URL
	want = strings.Replace(u, "https://", "", 1)
	if !strings.Contains(output, want) {
		t.Errorf("expected output to contain URL %q, got %q", want, output)
	}

	// Verify database was actually initialized
	store, err := db.New(t.Context(), app.Path.DB())
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer store.Close()

	if !store.IsInitialized(t.Context()) {
		t.Error("expected database to be initialized")
	}

	// Verify initial bookmark was inserted
	bm, err := store.ByID(t.Context(), 1)
	if err != nil {
		t.Fatalf("failed to get bookmark: %v", err)
	}
	if bm.URL != app.Info.URL {
		t.Errorf("expected URL %q, got %q", app.Info.URL, bm.URL)
	}
	if bm.Title != app.Info.Title {
		t.Errorf("expected title %q, got %q", app.Info.Title, bm.Title)
	}
}

func TestSuccessfulInitializationWithNonMainDatabase(t *testing.T) {
	d := testutil.NewDeps(t)
	app, err := d.Application(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	app.DBName = "test-db"
	app.Path.Database = filepath.Join(app.Path.Data, app.DBName)
	var buf bytes.Buffer
	d.WithWriter(&buf)

	err = initializeAction(t.Context(), app, d.Console())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	output := ansi.Remover(buf.String())
	want := "Initialized database: test-db"
	if !strings.Contains(output, want) {
		t.Errorf("expected output to contain '%s', got %q", want, output)
	}
	// Should not contain bookmark frame for non-main DB
	if strings.Contains(output, app.Info.Title) {
		t.Errorf("expected output to not contain title for non-main DB, got %q", output)
	}
}

func TestFailsWhenDatabaseAlreadyInitializedWithoutForceFlag(t *testing.T) {
	t.Skip("Update database initialization")
	d := testutil.NewDeps(t)
	app, err := d.Application(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Initialize database first time
	err = initializeAction(t.Context(), app, d.Console())
	if err != nil {
		t.Fatalf("first initialization failed: %v", err)
	}

	// Try to initialize again
	err = initializeAction(t.Context(), app, d.Console())
	if err == nil {
		t.Fatal("expected error when reinitializing without force flag")
	}
	if !errors.Is(err, db.ErrDBAlreadyInitialized) {
		t.Errorf("expected ErrDBAlreadyInitialized, got %v", err)
	}
}

func TestSucceedsWhenDatabaseAlreadyInitializedWithForceFlag(t *testing.T) {
	t.Skip("Update database initialization")
	d := testutil.NewDeps(t)
	app, err := d.Application(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Initialize database first time
	err = initializeAction(t.Context(), app, d.Console())
	if err != nil {
		t.Fatalf("first initialization failed: %v", err)
	}

	// Set force flag and try again
	app.Flags.Force = true
	err = initializeAction(t.Context(), app, d.Console())
	if err != nil {
		t.Errorf("expected no error with force flag, got %v", err)
	}
}

func TestFailsWhenInitReturnsErr(t *testing.T) {
	d := testutil.NewDeps(t)
	app, err := d.Application(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Set invalid DB path
	app.Path.Database = "/invalid/path/\x00/db"

	err = initializeAction(t.Context(), app, d.Console())

	if err == nil {
		t.Fatal("expected error with invalid DB path")
	}
}

func TestFailsWhenBookmarkInsertionFails(t *testing.T) {
	d := testutil.NewDeps(t)
	app, err := d.Application(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Set invalid bookmark data that would cause insertion to fail
	app.Info.URL = "" // Invalid bookmark

	err = initializeAction(t.Context(), app, d.Console())
	if err == nil {
		t.Fatal("expected error with invalid bookmark data")
	}
}

func TestParseAndStoreBookmarkTags(t *testing.T) {
	d := testutil.NewDeps(t)
	var buf bytes.Buffer
	d.WithWriter(&buf)

	app, err := d.Application(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = initializeAction(t.Context(), app, d.Console())
	if err != nil {
		t.Fatalf("initialization failed: %v", err)
	}

	store, err := db.New(t.Context(), app.Path.DB())
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer store.Close()

	bm, err := store.ByID(t.Context(), 1)
	if err != nil {
		t.Fatalf("failed to get bookmark: %v", err)
	}

	gotTags := strings.FieldsFunc(bm.Tags, func(r rune) bool {
		return r == ',' || r == ' '
	})
	expectedTags := []string{"golang", "awesome", "bookmarks", "cli"}
	got := len(gotTags)
	want := len(expectedTags)
	if got != want {
		t.Errorf("expected %d tags, got %v", want, gotTags)
	}

	for _, tag := range expectedTags {
		found := false
		for bmTag := range strings.SplitSeq(bm.Tags, ",") {
			if bmTag == "" {
				continue
			}
			if bmTag == tag {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected tag %q not found in %v", tag, bm.Tags)
		}
	}
}

type mockInserter struct {
	err error
}

func (m *mockInserter) InsertOne(ctx context.Context, b *bookmark.Bookmark) (int64, error) {
	return int64(42), m.err
}

func TestSeedNewRepo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		url        string
		title      string
		tags       string
		desc       string
		mockErr    error
		wantErrMsg string
	}{
		{
			name:       "normal_https_url",
			url:        "https://example.com",
			title:      "Example Setup",
			tags:       "setup, init",
			desc:       "Initial bookmark",
			mockErr:    nil,
			wantErrMsg: "",
		},
		{
			name:       "http_url_no_replacement",
			url:        "http://example.com",
			title:      "Insecure Setup",
			tags:       "http",
			desc:       "",
			mockErr:    nil,
			wantErrMsg: "",
		},
		{
			name:       "empty_values_edge_case",
			url:        "",
			title:      "",
			tags:       "",
			desc:       "",
			mockErr:    nil,
			wantErrMsg: "",
		},
		{
			name:       "multiple_https_occurrences_boundary",
			url:        "https://example.com/redirect?to=https://other.com",
			title:      "Multiple HTTPS",
			tags:       "redirect",
			desc:       "Should only replace the first https:// prefix",
			mockErr:    nil,
			wantErrMsg: "",
		},
		{
			name:       "complex_tags_parsing",
			url:        "https://tags-example.com",
			title:      "Tags parsing",
			tags:       " tag1 , tag2,  tag3 ",
			desc:       "Checks that messy tags don't break the seeding process",
			mockErr:    nil,
			wantErrMsg: "",
		},
		{
			name:       "insert_fails_returns_wrapped_error",
			url:        "https://error.com",
			title:      "Error Site",
			tags:       "",
			desc:       "",
			mockErr:    errors.New("database locked"),
			wantErrMsg: "failed to seed initial bookmark",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := testutil.NewApp(t)
			app.Info.URL = tt.url
			app.Info.Title = tt.title
			app.Info.Tags = tt.tags
			app.Info.Short = tt.desc

			r := &mockInserter{err: tt.mockErr}
			c := testutil.NewConsole(t, io.Discard)

			err := seedNewRepo(t.Context(), app, r, c)

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("seedNewRepo() expected error containing %q, got nil", tt.wantErrMsg)
				}
				if !strings.Contains(err.Error(), tt.wantErrMsg) {
					t.Fatalf("seedNewRepo() expected error containing %q, got %v", tt.wantErrMsg, err)
				}
				if !errors.Is(err, tt.mockErr) {
					t.Fatalf("seedNewRepo() expected wrapped error %v, got %v", tt.mockErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("seedNewRepo() unexpected error: %v", err)
			}
		})
	}
}
