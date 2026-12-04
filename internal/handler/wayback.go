package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	menu "github.com/mateconpizza/go-fzf"
	"github.com/mateconpizza/rotato"
	"golang.org/x/sync/errgroup"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/ui"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/git"
	"github.com/mateconpizza/gm/pkg/scraper/wayback"
)

type SnapshotResult struct {
	URL   string
	State string // "skipped", "error", "success"
	Msg   string
}

func newResult(u, s, m string) SnapshotResult {
	return SnapshotResult{URL: u, State: s, Msg: m}
}

func WaybackLatestSnapshot(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark, f *WaybackFlags) error {
	var (
		count atomic.Uint32
		p     = d.Console().Palette()
		dim   = p.Gray.With(p.Bold)
		total = uint32(len(bs))
	)

	results := make(chan SnapshotResult, len(bs))

	sp := rotato.New(
		rotato.WithPrefix("Snapshots"),
		rotato.WithPrefixDecorator(func(prefix string) string { // n/N <prefix>
			current := count.Load()
			return fmt.Sprintf("%s %s", prefix, dim.Sprintf("%d/%d", current, total))
		}),
		rotato.WithSpinnerColor(p.BrightGreen.With(p.Bold).Format),
		rotato.WithMessageColor(p.Yellow.Format),
		rotato.WithMessageDecorator(func(msg string) string { return "Fetching " + msg }),
		rotato.WithDoneMessageColor(p.BrightGreen.With(p.Italic).Format),
		rotato.WithFailMessageColor(p.BrightRed.Format),
	)

	sp.Start(ctx)

	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(runtime.NumCPU())

	for _, b := range bs {
		g.Go(func() error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				count.Add(1)

				sp.UpdateMesg(txt.Shorten(b.URL, 80))

				res := processBookmark(ctx, d, b, f)
				results <- res
				return nil
			}
		})
	}

	if err := g.Wait(); err != nil {
		sp.Fail(err.Error())
		close(results)

		return err
	}

	close(results)

	sp.Done()

	return printSummary(d.Console(), results)
}

// WaybackSnapshots fetches and updates archive snapshots for each bookmark.
func WaybackSnapshots(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark, f *WaybackFlags) error {
	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	ct := wayback.New(
		wayback.WithByYear(f.Year),
		wayback.WithLimit(f.Limit),
		wayback.WithTimeout(f.Timeout),
		wayback.WithLogger(app.Logger()),
	)

	c := d.Console()

	for _, b := range bs {
		if err := ctx.Err(); err != nil {
			return err
		}

		snapshots, err := fetchSnapshots(ctx, c, ct, b)
		if err != nil {
			slog.Debug("wayback snapshot:", "error", err)
			continue
		}

		snap, err := selectSnapshot(ctx, d, b, snapshots)
		if err != nil {
			if !errors.Is(err, menu.ErrActionAborted) {
				return err
			}
		}

		if snap.ArchiveURL == "" {
			continue
		}

		if err := applySnapshot(ctx, d, b, snap); err != nil {
			return err
		}
	}

	return nil
}

type WaybackFlags struct {
	Limit   int
	Year    int
	Latest  bool
	Timeout time.Duration
}

func WaybackLookup(f *WaybackFlags) func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
	return func(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
		app, err := d.Application(ctx)
		if err != nil {
			return err
		}

		op := waybackOp(f.Latest, f.Limit, f.Year)
		if !confirmWayback(ctx, d, bs, op) {
			return app.Failure()
		}

		if f.Latest {
			return WaybackLatestSnapshot(ctx, d, bs, f)
		}
		return WaybackSnapshots(ctx, d, bs, f)
	}
}

func WaybackList(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	if len(bs) == 0 {
		slog.Debug("URL archive: no items found")
		return app.Failure()
	}

	var sb strings.Builder
	for _, u := range bs {
		sb.WriteString(u.ArchiveURL)
		sb.WriteByte('\n')
	}
	fmt.Fprint(d.Writer(), sb.String())
	return nil
}

func WaybackMakeSnapshot(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
	c := d.Console()
	p := c.Palette()

	s := fmt.Sprintf("wayback machine: %s %d bookmarks", p.BrightGreen.Wrap("add", p.Bold), len(bs))
	if err := c.ConfirmLimit(ctx, len(bs), 10, s, false); err != nil {
		return err
	}

	for i := range bs {
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintf(d.Console().Writer(), "%v\n", bs[i])
	}

	return application.ErrNotImplementedYet
}

func confirmWayback(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark, op string) bool {
	c := d.Console()
	f, p := c.Frame(), c.Palette()

	d.Console().
		NewBannerBuilder().
		WithTitle("Wayback Machine: Fetch "+op).
		WithTitleGlyph(d.Console().Glyphs().Add).
		WithSubtitle("confirm bookmarks to query in the wayback machine").
		WithComment(" (ctrl-c to exit)").
		Build().
		Rowln().
		MidCln(p.BrightCyan.Sprint, p.BrightCyan.Sprintf("%d selected bookmarks:", len(bs))).
		Rowln()

	for i := range bs {
		if i >= wayback.MaxItems {
			f.Rowln(p.Dim.With(p.Italic).
				Sprintf("... and %d more", len(bs)-i))
			break
		}
		f.Midln(p.Dim.Sprintf("[%d] ", bs[i].ID) + bs[i].URL)
	}

	f.Rowln().Flush()

	return d.Console().Confirm(ctx, "continue?", "n")
}

func waybackOp(update bool, limit, year int) string {
	op := "all available snapshots"

	if update {
		return "latest snapshot"
	}
	if limit > 0 {
		op = fmt.Sprintf("up to %d snapshot(s)", limit)
	}
	if year > 0 {
		op += fmt.Sprintf(" from %d", year)
	}

	return op
}

func processBookmark(ctx context.Context, d *deps.Deps, b *bookmark.Bookmark, f *WaybackFlags) SnapshotResult {
	u := txt.Shorten(b.URL, 60)
	app, _ := d.Application(ctx)
	if b.ArchiveURL != "" && b.ArchiveTimestamp != "" && !app.Flags.Force {
		return newResult(u, "skipped", wayback.ErrAlreadyArchived.Error())
	}

	ct := wayback.New(
		wayback.WithTimeout(f.Timeout),
		wayback.WithLogger(app.Logger()),
	)

	s, err := ct.ClosestSnapshot(ctx, b.URL)
	if err != nil {
		return newResult(u, "error", err.Error())
	}

	b.ArchiveURL = s.ArchiveURL
	b.ArchiveTimestamp = s.ArchiveTimestamp

	r, _ := d.Repository()
	if err := r.UpdateOne(ctx, b); err != nil {
		return newResult(u, "error", err.Error())
	}

	return newResult(u, "success", "")
}

func printSummary(c *ui.Console, results <-chan SnapshotResult) error {
	var (
		skipped []SnapshotResult
		failed  []SnapshotResult
		success []SnapshotResult
	)

	for r := range results {
		switch r.State {
		case "skipped":
			skipped = append(skipped, r)

		case "error":
			failed = append(failed, r)

		case "success":
			success = append(success, r)
		}
	}

	p := c.Palette()
	dimmer := func(s string) string { return p.Gray.Wrap(" ("+s+")", p.Italic) }

	f := c.Frame().Reset()
	if len(skipped) > 0 {
		msg := p.BrightYellow.Sprintf("Skipped %d bookmarks", len(skipped))

		f.Warning(msg + dimmer(wayback.ErrAlreadyArchived.Error())).Ln().Flush()

		for _, r := range skipped {
			f.Midln(r.URL).Flush()
		}
	}

	if len(failed) > 0 {
		msg := p.BrightRed.Sprintf("Failed %d bookmarks", len(failed))
		f.Error(msg).Ln().Flush()

		for _, r := range failed {
			f.Midln(r.URL + dimmer(r.Msg)).Flush()
		}
	}

	if len(success) > 0 {
		msg := p.BrightGreen.Sprintf("Updated %d bookmarks", len(success))
		f.Success(msg).Ln().Flush()

		for _, r := range success {
			f.Midln(r.URL).Flush()
		}
	}

	return nil
}

func waybackMenu[T wayback.SnapshotInfo](c *ui.Console, app *application.App, opts ...menu.Option) *menu.Menu[wayback.SnapshotInfo] {
	p := c.Palette()
	opts = append(
		opts,
		menu.WithOutputColor(p.Enabled()),
		menu.WithHeader(p.BrightRed.Wrap("donate <3 "+wayback.DonationURL, p.Bold)),
		menu.WithCycle(),
	)

	dimmer := func(s string) string { return p.Gray.Wrap(" ("+s+")", p.Italic) }
	m := picker.New[wayback.SnapshotInfo](app, opts...)

	// format each item `YYYY MMM DD HH:MM (N days ago)`
	m.SetFormatter(func(s wayback.SnapshotInfo) string {
		absolute, relative, err := txt.TimeWithAgo(s.ArchiveTimestamp)
		if err != nil {
			return p.BrightYellow.Wrap("wayback: error", p.Italic)
		}
		return absolute + dimmer(relative)
	})

	return m
}

// formatTime returns a string formatted YYYY MMM DD HH:MM (N days ago).
func formatTime(label, ts string, muted func(s string) string) string {
	absolute, relative, err := txt.TimeWithAgo(ts)
	if err != nil {
		return err.Error()
	}

	return txt.PaddedLine(
		label,
		absolute+muted(relative),
	)
}

// fetchSnapshots fetches the wayback snapshots for a single bookmark.
func fetchSnapshots(ctx context.Context, c *ui.Console, ct *wayback.WaybackMachine, b *bookmark.Bookmark) ([]wayback.SnapshotInfo, error) {
	p := c.Palette()
	u := txt.Shorten(b.URL, 60)

	timeout := ct.Timeout()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	deadline, _ := ctx.Deadline()

	sp := rotato.New(
		rotato.WithPrefix("Snapshots"),
		rotato.WithSpinnerColor(p.BrightGreen.With(p.Bold).Format),
		rotato.WithMessage("fetching "+p.Italic.Sprint(u)),
		rotato.WithMessageDecorator(func(msg string) string {
			remaining := max(time.Until(deadline).Round(time.Second), 0)
			return msg + " " + p.Dim.Sprint(rotato.CountdownDecorator(remaining))
		}),
	)

	sp.Start(ctx)

	snapshots, err := ct.Snapshots(ctx, b.URL)
	if err != nil {
		sp.Fail(p.Red.Sprint(err.Error()))
		return nil, err
	}

	sp.Done(fmt.Sprintf(
		"%d snapshots from %s",
		len(snapshots),
		p.Dim.Wrap(txt.Shorten(u, c.MinWidth()), p.Italic),
	))

	return snapshots, nil
}

// selectSnapshot shows the current archive info.
func selectSnapshot(ctx context.Context, d *deps.Deps, b *bookmark.Bookmark, snaps []wayback.SnapshotInfo) (wayback.SnapshotInfo, error) {
	c := d.Console()

	dimmer := func(s string) string { return c.Palette().Gray.Wrap(" ("+s+")", c.Palette().Italic) }

	if b.ArchiveURL != "" {
		c.Frame().
			Midln(formatTime("Current:", b.ArchiveTimestamp, dimmer)).
			Flush()
	}

	app, err := d.Application(ctx)
	if err != nil {
		return wayback.SnapshotInfo{}, err
	}

	m := waybackMenu(
		c,
		app,
		menu.WithFooter(b.URL),
	)

	selected, err := m.Select(ctx, snaps)
	if err != nil {
		return wayback.SnapshotInfo{}, err
	}

	return selected[0], nil
}

// applySnapshot persists the selected snapshot to the bookmark and reports the result.
func applySnapshot(ctx context.Context, d *deps.Deps, b *bookmark.Bookmark, snap wayback.SnapshotInfo) error {
	b.ArchiveURL = snap.ArchiveURL
	b.ArchiveTimestamp = snap.ArchiveTimestamp

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	r, err := d.Repository()
	if err != nil {
		return err
	}

	if err := r.UpdateOne(ctx, b); err != nil {
		return fmt.Errorf("updating: %w", err)
	}

	c := d.Console()
	dimmer := func(s string) string { return c.Palette().Gray.Wrap(" ("+s+")", c.Palette().Italic) }

	c.Frame().
		Midln(formatTime("New:", b.ArchiveTimestamp, dimmer)).
		Flush()

	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	msg := git.NewRepo(r.BaseName(), "").
		CommitMsg(git.RepoAction("wayback lookup"), "")

	return persistFunc(ctx, app, PersistParams{
		Repo:  r,
		Old:   b,
		Fresh: b,
		Msg:   msg,
		OnPersisted: func() error {
			return c.Print(ctx, c.SuccessMesg("bookmark updated\n"))
		},
	})
}
