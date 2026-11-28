package git

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

type (
	MgrOption func(*MgrOptions)

	MgrOptions struct {
		g       *Git
		fileMgr *fileManager
		logger  *slog.Logger
		enabled bool
	}
)

func WithGit(g *Git) MgrOption               { return func(mo *MgrOptions) { mo.g = g } }
func WithMgrEnabled(b bool) MgrOption        { return func(mo *MgrOptions) { mo.enabled = b } }
func WithMgrLogger(l *slog.Logger) MgrOption { return func(mo *MgrOptions) { mo.logger = l } }

type Mgr struct {
	*MgrOptions

	root    string
	tracker *Tracker
}

func NewManager(rootDir string, opts ...MgrOption) (*Mgr, error) {
	o := &MgrOptions{
		fileMgr: newFileManager(),
		logger:  slog.New(slog.DiscardHandler),
		enabled: true,
	}
	for _, opt := range opts {
		opt(o)
	}

	t := newTracker(rootDir, o.logger)
	if err := t.load(); err != nil {
		return nil, err
	}

	if o.g == nil {
		g, err := New(rootDir)
		if err != nil {
			return nil, err
		}
		o.g = g
	}

	o.logger = o.logger.With("cmp", "git-manager")

	return &Mgr{
		root:       rootDir,
		tracker:    t,
		MgrOptions: o,
	}, nil
}

func (gm *Mgr) Root() string                                  { return gm.root }
func (gm *Mgr) IsEnabled() bool                               { return gm.enabled }
func (gm *Mgr) IsInitialized() bool                           { return fileExists(gm.root) }
func (gm *Mgr) IsAvailable() bool                             { return gm.IsEnabled() && gm.IsInitialized() }
func (gm *Mgr) Git() *Git                                     { return gm.g }
func (gm *Mgr) IsTracked(name string) bool                    { return gm.tracker.contains(name) }
func (gm *Mgr) Repos() []string                               { return gm.tracker.list() }
func (gm *Mgr) WriteRepos() error                             { return gm.tracker.write() }
func (gm *Mgr) Track(names ...string) error                   { return gm.tracker.track(names...) }
func (gm *Mgr) SetCfg(ctx context.Context, k, v string) error { return gm.g.SetCfgLocal(ctx, k, v) }

func (gm *Mgr) Commit(ctx context.Context, msg CommitMessage) error {
	return gm.g.commitIfChanged(ctx, msg)
}

func (gm *Mgr) CommitEmpty(ctx context.Context, msg CommitMessage) error {
	return gm.g.commitEmpty(ctx, msg)
}

func (gm *Mgr) Init(ctx context.Context, force bool) error {
	if force {
		gm.tracker.reset()
	}
	return gm.g.Init(ctx, force)
}

func (gm *Mgr) NewRepo(name string, opts ...RepoOptFunc) *Repo {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	return NewRepo(name, filepath.Join(gm.Root(), name), opts...)
}

// Apply runs fn, which changes the repo's files, and then saves the changes.
func (gm *Mgr) Apply(ctx context.Context, msg CommitMessage, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	return gm.Commit(ctx, msg)
}

func (gm *Mgr) Drop(ctx context.Context, gr *Repo) error {
	log := gm.log().With("stage", "drop", "repo", gr.Name())

	keep := map[string]struct{}{
		SummaryFileName: {},
	}
	if err := gm.fileMgr.removeExcept(gr.fullpath, keep); err != nil {
		log.Error("removing repository files", "error", err)
		return err
	}
	return gm.Commit(ctx, gr.CommitMsg(Drop, "repo"))
}

func (gm *Mgr) Untrack(ctx context.Context, gr *Repo) error {
	log := gm.log().With("stage", "untrack", "repo", gr.Name())

	if !gm.IsTracked(gr.Name()) {
		log.Debug("repository not tracked")
		return fmt.Errorf("%w: %q", ErrGitNotTracked, gr.Name())
	}

	if err := gm.tracker.untrack(gr.Name()); err != nil {
		log.Error("untracking repository", "error", err)
		return err
	}

	if err := gm.WriteRepos(); err != nil {
		log.Error("writing tracked repositories", "error", err)
		return err
	}

	if err := gm.fileMgr.remove(gr.Fullpath()); err != nil {
		log.Error("removing repository directory", "error", err)
		return err
	}

	return gm.Commit(ctx, gr.CommitMsg(Delete, "tracking"))
}

// Push pushes any unpushed commits to the configured upstream remote.
func (gm *Mgr) Push(ctx context.Context) error {
	log := gm.log().With("stage", "push")

	g := gm.Git()
	remote, err := g.Remote(ctx)
	if err != nil || remote == "" {
		log.Debug("remote", "error", err)
		return ErrGitNoUpstream
	}

	if err := g.SetUpstream(ctx, gm.root); err != nil {
		if !errors.Is(err, ErrGitUpstreamExists) {
			return err
		}
	}

	should, err := g.HasUnpushedCommits(ctx)
	if err != nil {
		log.Error("unpushed commits", "error", err)
		return err
	}
	if !should {
		log.Debug("repository is up to date")
		return ErrGitUpToDate
	}

	log.Debug("pushing commits", "remote", remote)

	if err := g.Push(ctx); err != nil {
		return err
	}

	log.Info("commits pushed", "remote", remote)
	return nil
}

func (gm *Mgr) Rename(ctx context.Context, oldName, newName string) error {
	l := gm.log().With("stage", "rename")

	strip := func(s string) string { return strings.TrimSuffix(s, filepath.Ext(s)) }

	oldBase := strip(oldName)
	newBase := strip(newName)

	if oldBase == "" || newBase == "" {
		return fmt.Errorf("%w: name cannot be empty: old: %q, new: %q", os.ErrInvalid, oldBase, newBase)
	}

	if oldBase == newBase || !gm.IsTracked(oldBase) {
		return nil
	}

	src := filepath.Join(gm.root, oldBase)
	dest := filepath.Join(gm.root, newBase)

	l.Debug("renaming git repo", "old", oldBase, "new", newBase)

	if err := gm.fileMgr.rename(src, dest); err != nil {
		return fmt.Errorf(
			"failed to move git repo from %q to %q: %w",
			oldBase, newBase, err,
		)
	}

	// untrack oldRepo and track newRepo
	if err := gm.tracker.untrack(oldBase); err != nil {
		l.Error("failed to untrack repo", "repo", oldBase, "err", err)
		return err
	}
	if err := gm.tracker.track(newBase); err != nil {
		l.Error("failed to track repo", "repo", newBase, "err", err)
		return err
	}
	if err := gm.WriteRepos(); err != nil {
		return fmt.Errorf("failed to update tracker after rename: %w", err)
	}

	gr := gm.NewRepo(newBase)

	sum, err := gr.Summary()
	if err != nil {
		return err
	}
	if err := gr.WriteSummary(sum); err != nil {
		return err
	}

	if err := gm.Commit(ctx, gr.CommitMsg(Rename, oldBase)); err != nil {
		l.Error("failed to commit repo rename", "repo", newBase, "err", err)
		return err
	}
	l.Info("renamed git repo", "old", oldBase, "new", newBase)
	return nil
}

func (gm *Mgr) log() *slog.Logger {
	if gm.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return gm.logger
}
