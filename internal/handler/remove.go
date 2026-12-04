package handler

import (
	"context"

	files "github.com/mateconpizza/gofiles"

	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/pkg/bookmark"
)

// Remove prompts the user the records to remove.
func Remove(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	r, err := d.Repository()
	if err != nil {
		return err
	}
	defer r.Close()

	log := app.Logger().With("op", "remove-bookmarks")
	r.SetLogger(log)

	rm := func() error {
		if err := removeRecords(ctx, r, app, d.Console(), bs); err != nil {
			return err
		}
		log.Info("bookmarks removed", "count", len(bs))
		return nil
	}

	if err := validateRemove(bs, app.Flags.Force, app.Abort()); err != nil {
		return err
	}

	if app.Flags.Force || app.Flags.Yes {
		return rm()
	}

	p := d.Console().Palette()
	value := func(s string) string {
		return p.BrightYellow.With(p.Italic).Sprint(
			files.CollapseHomeDir(s),
		)
	}

	d.Console().NewBannerBuilder().
		WithTitle("Remove Bookmarks").
		WithTitleColor(p.BrightRed.With(p.Bold).Sprint).
		WithTitleGlyph(app.UI.Glyphs().Del).
		WithSubtitle("this action cannot be undone").
		WithComment(" (ctrl-c to exit)").
		Build().
		Rowln().
		Midln("source: " + value(app.Path.DB())).
		Rowln().
		Rowln().
		Flush()

	t := d.Console().Term()
	defer t.CancelInterruptHandler()

	bs, err = confirmRemove(ctx, app, d.Console(), bs)
	if err != nil {
		return err
	}

	return rm()
}
