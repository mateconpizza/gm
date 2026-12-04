package gitops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	menu "github.com/mateconpizza/go-fzf"
	files "github.com/mateconpizza/gofiles"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/bookmark/port"
	"github.com/mateconpizza/gm/internal/dbops"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/locker/enc"
	"github.com/mateconpizza/gm/internal/picker"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/db"
	"github.com/mateconpizza/gm/pkg/git"
)

func Clone(ctx context.Context, d *deps.Deps) error {
	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	// keep temp path lifecycle here so the defer cleanly wipes it out at the
	// very end
	tmpPath := filepath.Join(os.TempDir(), app.Name+"-clone")
	log := app.Logger().With("op", "clone", "tmp_path", tmpPath)

	if files.Exists(tmpPath) {
		log.Debug("removing existing clone temp directory")
		_ = files.RemoveAll(tmpPath)
	}
	fn := func() {
		log.Debug("cleaning up clone temp directory")
		_ = files.RemoveAll(tmpPath)
	}
	defer fn()

	t := d.Console().Term()
	t.SetInterruptFn(func(err error) {
		log.Warn("clone interrupted, cleaning up", "error", err)
		fn()
		app.Exit(err)
	})

	gp, err := newGitPuller(ctx, d, app, tmpPath)
	if err != nil {
		log.Error("failed to create git puller", "error", err)
		return err
	}

	rc, err := resolveConfig(tmpPath)
	if err != nil {
		log.Error("failed to resolve clone configuration", "error", err)
		return err
	}

	log.Debug("configuration resolved successfully", "encryption", rc.Encryption)

	for _, gr := range gp.Repos() {
		repoLog := log.With("repo", gr.Name())
		if rc.Encryption != enc.None &&
			!t.Confirm(ctx, fmt.Sprintf("read encrypted (%s) repository %q?", rc.Encryption, gr.Name()), "yes") {
			repoLog.Debug("user skipped encrypted repository")
			continue
		}

		repoLog.Debug("processing repository")
		if err := processRepo(ctx, d, gp, gr); err != nil {
			repoLog.Error("failed to process repository", "error", err)
			return err
		}
	}

	log.Debug("completed successfully")
	return nil
}

func newGitPuller(ctx context.Context, d *deps.Deps, app *application.App, tmpPath string) (*GitPuller, error) {
	gm, err := app.Git.Manager()
	if err != nil {
		return nil, err
	}

	g := gm.Git()

	if err := g.CloneInto(ctx, app.Git.Remote, tmpPath); err != nil {
		return nil, fmt.Errorf("cloning remote repo: %w", err)
	}

	gp := NewPuller(d.Console(), tmpPath, g.Root(), WithPullerLogger(app.Logger()))
	if err := gp.Pull(app.Session()); err != nil {
		return nil, err
	}

	m := picker.New[*git.Repo](
		app,
		menu.WithHeader("select repo/s"),
		menu.WithHeaderLabel(" import from git "),
		menu.WithHeader("select record/s to import"),
		menu.WithInterruptFn(d.Console().Term().InterruptFn()),
		menu.WithMultiSelection(),
	)

	p := d.Console().Palette()
	dimmer := p.Dim.With(p.Italic)
	m.SetFormatter(func(gr *git.Repo) string {
		name := gr.Name()
		if name == files.StripExts(application.MainDBName) {
			name = p.BrightYellow.Wrap(gr.Name(), p.Bold)
		}
		return txt.PaddedLine(name, dimmer.Sprintf("(%s)", gr.String()))
	})

	err = gp.selection(ctx, m, d.Console())
	if err != nil {
		return nil, err
	}

	return gp, nil
}

func processRepo(ctx context.Context, d *deps.Deps, gp *GitPuller, gr *git.Repo) error {
	if err := gp.Read(ctx, gr); err != nil {
		return err
	}

	if err := gp.printDetails(gr); err != nil {
		if errors.Is(err, git.ErrGitRepoEmpty) {
			return nil // move to next
		}
		return err
	}

	return handleImportLoop(ctx, d, gr)
}

func handleImportLoop(ctx context.Context, d *deps.Deps, gr *git.Repo) error {
	var (
		c    = d.Console()
		p    = c.Palette()
		opts = []string{"merge", "create", "select", "abort"}
		bs   = gr.Bookmarks()
	)

	for {
		opt, err := c.Choose(ctx, p.Bold.Wrap(gr.Name(), p.Italic)+": import bookmarks?", opts, "m")
		if err != nil {
			return err
		}

		switch opt {
		case "abort":
			return application.ErrActionAborted
		case "merge":
			return insertRecords(ctx, d, bs)
		case "create":
			return handleCreateRepoMode(ctx, d, gr, bs)
		case "select":
			app, err := d.Application(ctx)
			if err != nil {
				return err
			}

			fm := app.UI.Formatter()
			fm.Menu.Opts = append(fm.Menu.Opts, menu.WithMultiSelection())
			m := picker.New[*bookmark.Bookmark](app, fm.Menu.Opts...)
			m.SetFormatter(func(b *bookmark.Bookmark) string {
				return fm.Render(c, b)
			})

			bs, err = m.Select(ctx, bs)
			if err != nil {
				return err
			}

			if idx := slices.Index(opts, "select"); idx != -1 {
				opts = slices.Delete(opts, idx, len(opts))
			}
		}
	}
}

func handleCreateRepoMode(ctx context.Context, d *deps.Deps, gr *git.Repo, bs []*bookmark.Bookmark) error {
	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	p := filepath.Join(app.Path.Home(), gr.Name())
	p = files.EnsureExt(p, ".db")

	if files.Exists(p) {
		c := d.Console()
		p = renameRepo(p)
		c.Warning(fmt.Sprintf("%q repo already exists\n", gr.Name())).
			Info(fmt.Sprintf("renamed to %q\n", filepath.Base(p))).
			Rowln().
			Flush()
	}

	return createRepo(ctx, d, p, bs)
}

func insertRecords(ctx context.Context, d *deps.Deps, bs []*bookmark.Bookmark) error {
	r, err := d.Repository()
	if err != nil {
		return err
	}

	bs, err = port.DeduplicateReport(ctx, d.Console(), r, bs)
	if err != nil {
		return err
	}

	c := d.Console()
	if len(bs) == 0 {
		_ = c.Print(ctx, c.Warning("nothing to import\n").StringReset())
		return nil
	}

	if err := r.InsertMany(ctx, bs); err != nil {
		return err
	}

	return c.Print(
		ctx,
		c.SuccessMesg("inserted ", len(bs), " into ", r.BaseName()+"\n"),
	)
}

func createRepo(ctx context.Context, d *deps.Deps, repoPath string, bs []*bookmark.Bookmark) error {
	r, err := db.Init(ctx, repoPath)
	if err != nil {
		return err
	}
	defer r.Close()

	if err := r.InsertMany(ctx, bs); err != nil {
		return err
	}

	c := d.Console()
	defer func() {
		c.Frame().Reset().
			Success("Initialized database: " + c.Palette().Italic.Sprint(r.Name()) + "\n").Flush()
	}()

	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	return dbops.MigrationsStatus(ctx, r, app, c)
}

func renameRepo(path string) string {
	t := time.Now().Format(txt.TimeLayout)
	base := files.StripExts(path)
	root := filepath.Dir(base)
	name := files.StripExts(filepath.Base(path))

	return files.EnsureExt(
		filepath.Join(root, name+"-"+t),
		".db",
	)
}
