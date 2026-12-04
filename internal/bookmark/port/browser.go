package port

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	menu "github.com/mateconpizza/go-fzf"
	"github.com/mateconpizza/rotato"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/bookmark/metadata"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/sys/browser"
	"github.com/mateconpizza/gm/internal/sys/browser/blink"
	"github.com/mateconpizza/gm/internal/sys/browser/gecko"
	"github.com/mateconpizza/gm/internal/ui"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/db"
)

type FlagsBrowserImport struct {
	Path string
	Type string // gecko, blink
	Args []string
}

// ImportFromBrowser imports bookmarks from a supported browser.
func ImportFromBrowser(f *FlagsBrowserImport) func(ctx context.Context, d *deps.Deps) error {
	return func(ctx context.Context, d *deps.Deps) error {
		app, err := d.Application(ctx)
		if err != nil {
			return err
		}

		log := app.Logger().With("op", "import-from-browser")

		b, err := resolveBrowser(ctx, app, f, log)
		if err != nil {
			return err
		}

		profiles, err := b.Profiles(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", strings.ToLower(b.Name()), err)
		}

		n := len(profiles)
		if n == 0 {
			return browser.ErrNoProfiles
		}

		c := d.Console()
		printImportBanner(app, c, b.Name(), profiles)

		if n > 1 {
			profiles, err = selectProfiles(ctx, log, app, c, profiles)
			if err != nil {
				return err
			}
		}

		bs, err := extractBookmarks(ctx, log, profiles)
		if err != nil {
			return err
		}

		r, err := d.Repository()
		if err != nil {
			return err
		}

		bs, err = parseFoundInBrowser(ctx, r, app, c, bs)
		if err != nil {
			return fmt.Errorf("process imported bookmarks: %w", err)
		}

		log.Debug("browser bookmarks processed", "browser", b.Name(), "count", len(bs))
		return importPipeline(ctx, d, "browser", b.Name(), bs)
	}
}

func chooseBrowser(ctx context.Context, app *application.App, args []string, log *slog.Logger) (browser.Browser, error) {
	browser.Reg.Add(gecko.Defaults()...)
	browser.Reg.Add(blink.Defaults()...)

	sel, err := selectBrowser(ctx, app, args, browser.Reg.All())
	if err != nil {
		if errors.Is(err, context.Canceled) {
			log.Debug("browser selection canceled")
		}
		return nil, err
	}

	return sel, nil
}

// printImportBanner
//
//	▪ Import Bookmarks from Browser (ctrl-c to exit)
//	+ merge bookmarks into your collection
//	|
//	+ BrowserName (n profiles found)
//	|
//	+ profile1 (n bookmarks)
//	+ profile2 (n bookmarks)
//	+ profile3 (n bookmarks)
func printImportBanner(app *application.App, c *ui.Console, name string, profiles []*browser.Profile) {
	p := c.Palette()
	f := c.NewBannerBuilder().
		WithTitle("Import Bookmarks from Browser").
		WithTitleGlyph(app.UI.Glyphs().Add).
		WithTitleColor(p.BrightGreen.With(p.Bold).Sprint).
		WithSubtitle("merge bookmarks into your collection").
		WithComment(" (ctrl-c to exit)").
		Build().
		Rowln().
		Mid(name).
		Textln(p.Dim.Sprintf(" (%d profiles found)", len(profiles))).
		Rowln()

	defer f.Flush()

	for i, prof := range profiles {
		row := f.Mid
		if i == len(profiles)-1 {
			row = f.Footer
		}
		row(prof.Name).
			Textln(p.Dim.Sprintf(" (%d bookmarks)", len(prof.Bookmarks)))
	}
}

func extractBookmarks(ctx context.Context, l *slog.Logger, profiles []*browser.Profile) ([]*bookmark.Bookmark, error) {
	log := l.With("stage", "extract-bookmarks")

	var bs []*bookmark.Bookmark

	for _, p := range profiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		fresh, duplicates := bookmark.DeduplicateURL(bs, p.Bookmarks)
		bs = append(bs, fresh...)

		if len(duplicates) > 0 {
			log.Debug("duplicate bookmarks skipped",
				"profile", p.SysName,
				"count", len(duplicates),
			)
		}
	}

	if len(bs) == 0 {
		return nil, bookmark.ErrBookmarkNotFound
	}

	return bs, nil
}

// parseFoundInBrowser processes the bookmarks found from the import
// browser process.
func parseFoundInBrowser(ctx context.Context, r *db.SQLite, app *application.App, c *ui.Console, bs []*bookmark.Bookmark) ([]*bookmark.Bookmark, error) {
	bs, err := DeduplicateReport(ctx, c, r, bs)
	if err != nil {
		return nil, err
	}

	if len(bs) == 0 {
		c.Frame().Reset().Error("no bookmark found\n").Flush()
		return bs, app.Failure()
	}

	p := c.Palette()
	q := fmt.Sprintf("scrape missing data from %d bookmarks found?", len(bs))
	if !c.Confirm(ctx, q, "n") {
		return bs, nil
	}

	sp := rotato.New(
		rotato.WithSpinnerColor(p.Gray.Format),
		rotato.WithMessage("scraping missing data..."),
		rotato.WithPrefixColor(p.Gray.Format),
		rotato.WithMessageColor(p.BrightGreen.With(p.Italic).Format),
		rotato.WithDoneMessageColor(p.BrightGreen.With(p.Italic).Format),
		rotato.WithDoneSymbolColor(p.BrightGreen.With(p.Bold).Format),
	)

	if err := metadata.ScrapeDescriptions(ctx, sp, bs, app.Logger()); err != nil {
		return nil, fmt.Errorf("scrapping missing description: %w", err)
	}

	return bs, nil
}

// selectBrowser returns the key of the browser selected by the user.
func selectBrowser(ctx context.Context, app *application.App, args []string, browsers []browser.Browser) (browser.Browser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m := picker.New[browser.Browser](
		app,
		menu.WithHeader("select a browser to import from"),
		menu.WithLogger(app.Logger().With("op", "select-browser")),
		menu.WithArgs(func(b *menu.ArgsBuilder) *menu.ArgsBuilder {
			if len(args) > 0 {
				return b.Custom("--query=" + args[0])
			}
			return b
		}),
	)

	browsers, err := m.Select(ctx, browsers)
	if err != nil {
		return nil, err
	}

	return browsers[0], nil
}

func setupMenu(app *application.App, l *slog.Logger) *menu.Menu[*browser.Profile] {
	h := "select profile/s to import from " +
		app.UI.Glyphs().Sep +
		" use <TAB> for multi-selection"

	return picker.New[*browser.Profile](
		app,
		menu.WithLogger(l),
		menu.WithHeader(h),
		menu.WithMultiSelection(),
		menu.WithHeaderKeymaps(),
		menu.WithKeybinds(menu.KeymapToggleAll()),
	)
}

func newBrowser(p, t string, l *slog.Logger) browser.Browser {
	l.Debug("user-browser", "path", p, "type", t)
	switch t {
	case gecko.Engine:
		return gecko.Custom(filepath.Base(p), p)
	case blink.Engine:
		return blink.Custom(filepath.Base(p), p)
	default:
		return nil
	}
}

func selectProfiles(ctx context.Context, l *slog.Logger, app *application.App, c *ui.Console, p []*browser.Profile) ([]*browser.Profile, error) {
	opt, err := c.Choose(ctx, "process all profiles?", []string{"yes", "select"}, "yes")
	if err != nil {
		return nil, err
	}

	if opt == "select" {
		m := setupMenu(app, l)
		p, err = m.Select(ctx, p)
		if err != nil {
			return nil, err
		}
	}

	return p, nil
}

func resolveBrowser(ctx context.Context, app *application.App, f *FlagsBrowserImport, log *slog.Logger) (browser.Browser, error) {
	var err error
	b := newBrowser(f.Path, f.Type, log)

	if b == nil {
		b, err = chooseBrowser(ctx, app, f.Args, log)
		if err != nil {
			return nil, err
		}
	}

	b.SetLogger(log)
	return b, nil
}
