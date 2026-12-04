package handler

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/bookmark/metadata"
	"github.com/mateconpizza/gm/internal/deps"
	"github.com/mateconpizza/gm/internal/editor"
	"github.com/mateconpizza/gm/internal/gitops"
	"github.com/mateconpizza/gm/internal/sys"
	"github.com/mateconpizza/gm/internal/sys/terminal"
	"github.com/mateconpizza/gm/internal/ui"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/frame"
	"github.com/mateconpizza/gm/internal/ui/txt"
	"github.com/mateconpizza/gm/pkg/ansi"
	"github.com/mateconpizza/gm/pkg/bookmark"
	"github.com/mateconpizza/gm/pkg/scraper"
)

type clipboardReader func(ctx context.Context, c console) string

type takeInput func(prompt string) string

type tagStore interface {
	TagsCounter(ctx context.Context) (map[string]int, error)
}

type bookmarkStore interface {
	BaseName() string
	Stats(ctx context.Context, dest any) error
	All(ctx context.Context) ([]*bookmark.Bookmark, error)
	ByID(ctx context.Context, bID int) (*bookmark.Bookmark, error)
	InsertOne(ctx context.Context, b *bookmark.Bookmark) (int64, error)
	UpdateOne(ctx context.Context, b *bookmark.Bookmark) error
	Close()
}

type metadataScraper interface {
	Start(ctx context.Context) error

	Title() (string, error)
	Desc() (string, error)
	Favicon() (string, error)
	Keywords() (string, error)
	TagsRepo() ([]string, error)
}

type tagTerminal interface {
	ChooseTags(ctx context.Context, prompt string, items map[string]int) (string, error)
	ClearLine(n int)
}

type console interface {
	Frame() *frame.Frame
	Palette() *ansi.Palette
	Term() *terminal.Term
	Writer() io.Writer
	Glyphs() *formatter.Glyphs
	NewBannerBuilder() *ui.BannerConfig

	Confirm(ctx context.Context, q, def string) bool
	SuccessMesg(a ...any) string
	Print(ctx context.Context, s string) error
}

type bookmarkTemp struct {
	title, desc, tags, favicon string
}

const pad = 8

func padding(label, value string) string {
	return txt.PaddedLineWithWidth(label, value, pad)
}

func AddBookmark(ctx context.Context, d *deps.Deps, args []string, title, tags string) error {
	r, err := d.Repository()
	if err != nil {
		return err
	}
	defer r.Close()

	c, p := d.Console(), d.Console().Palette()
	name := p.BrightYellow.With(p.Bold).Sprint(r.BaseName())
	subtitle := p.Dim.With(p.Italic).Sprint(txt.PaddedLine("repository", name))

	c.NewBannerBuilder().
		WithTitle("Add Bookmark").
		WithTitleGlyph(c.Glyphs().Add).
		WithComment(" (ctrl-c to exit)").
		WithSubtitle(subtitle).
		Build().
		Rowln().
		Flush()

	b := bookmark.New()
	if err := parseNewBookmark(ctx, d, b, args, title, tags); err != nil {
		return err
	}
	if err := bookmark.Validate(b); err != nil {
		return err
	}
	if err := saveNewBookmark(ctx, d, b); err != nil {
		return err
	}

	return c.Print(ctx, c.SuccessMesg("bookmark added\n"))
}

// parseNewBookmark fetch metadata and parses the new bookmark.
func parseNewBookmark(ctx context.Context, d *deps.Deps, b *bookmark.Bookmark, args []string, title, tags string) error {
	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	log := app.Logger().With("stage", "new-bookmark")

	c := d.Console()
	newURL, err := newURLFromArgs(ctx, c, args, c.Term().Input, readURLFromClipboard, log)
	if err != nil {
		log.Error("failed to resolve URL from arguments", "error", err)
		return err
	}

	log = log.With("url", newURL)

	r, err := d.Repository()
	if err != nil {
		return err
	}
	r.SetLogger(log)

	if bm, exists := r.Has(ctx, newURL); exists {
		log.Warn("bookmark already exists", "existing_id", bm.ID)
		return fmt.Errorf("%w with id=%d", bookmark.ErrBookmarkDuplicate, bm.ID)
	}

	bTemp := &bookmarkTemp{}
	bTemp.title = title
	bTemp.tags = tags

	sc := scraper.New(
		newURL,
		scraper.WithSpinner(NewSpinner(app.Flags.Color)),
		scraper.WithLogger(log),
	)

	// fetch title, description and tags
	fetchTitleAndDesc(ctx, c, sc, bTemp, log)

	if err := tagsFromArgs(ctx, d, c.Term(), sc, bTemp, log); err != nil {
		log.Error("failed to parse tags", "error", err)
		return err
	}

	b.URL = newURL
	b.Title = bTemp.title
	b.Desc = strings.Join(txt.SplitIntoChunks(bTemp.desc, c.Term().MinWidth()), "\n")
	b.Tags = bookmark.ParseTags(bTemp.tags)
	b.FaviconURL = bTemp.favicon

	log.Debug("bookmark successfully parsed", "title", b.Title, "tags_count", len(strings.FieldsFunc(b.Tags, func(r rune) bool {
		return r == ',' || r == ' '
	})))

	return nil
}

// readURLFromClipboard checks if there a valid URL in the clipboard.
func readURLFromClipboard(ctx context.Context, c console) string {
	cb := sys.ReadClipboard()
	if !ValidURL(cb) {
		return ""
	}

	f, p := c.Frame(), c.Palette()
	m := p.BrightMagenta.Sprint

	f.MidCln(m, padding(m("URL"), p.Gray.Sprint(cb)))

	lines := txt.CountLines(f.String())
	f.Flush()

	t := c.Term()
	if err := c.Term().ConfirmErr(ctx, "found valid URL in clipboard, use URL?", "y"); err != nil {
		t.ClearLine(lines)
		return ""
	}

	t.ClearLine(1)

	return cb
}

// newURLFromArgs parse URL from args.
func newURLFromArgs(ctx context.Context, c console, args []string, ti takeInput, cr clipboardReader, log *slog.Logger) (string, error) {
	log = log.With("stage", "new-url-from-args")

	f, p := c.Frame(), c.Palette()
	m := p.BrightMagenta.Sprint
	defer f.Flush()

	// checks if url is provided
	if len(args) > 0 {
		bURL := strings.TrimRight(args[0], "\n")
		log.Debug("url from args", "nargs", len(args), "length", len(bURL))
		f.MidCln(m, padding(m("URL"), p.Gray.Sprint(bURL)))

		return bURL, nil
	}

	// checks clipboard
	cb := cr(ctx, c)
	if cb != "" {
		log.Debug("url from clipboard", "length", len(cb))
		return cb, nil
	}
	log.Debug("clipboard empty, prompting")

	if err := ctx.Err(); err != nil {
		log.Debug("context done before prompt", "cause", context.Cause(ctx))
		return "", err
	}

	f.MidCln(m, padding(m("URL"), ""))

	bURL := ti(" ")
	if bURL == "" {
		log.Debug("empty url from prompt")
		return bURL, metadata.ErrURLEmpty
	}
	log.Debug("url from prompt", "length", len(bURL))

	return bURL, nil
}

func tagsFromArgs(ctx context.Context, d *deps.Deps, t tagTerminal, sc metadataScraper, b *bookmarkTemp, log *slog.Logger) error {
	log = log.With("stage", "tags-from-args")

	c := d.Console()
	f, p := c.Frame(), c.Palette()
	blue := p.BrightBlue.Sprint

	f.FooterC(blue, padding(blue("Tags"), ""))

	if b.tags != "" {
		b.tags = bookmark.ParseTags(b.tags)
		log.Debug("using provided tags")
		f.Textln(p.Gray.Wrap(b.tags, p.Italic)).Flush()
		return nil
	}

	r, err := d.Repository()
	if err != nil {
		log.Error("failed to get repository", "error", err)
		return err
	}

	app, err := d.Application(ctx)
	if err != nil {
		log.Error("failed to get application", "error", err)
		return err
	}

	log.Debug("resolving tags", "force", app.Flags.Force)

	tr := newTagResolver(r, sc, t, log)
	tags, err := tr.resolve(ctx, app.Flags.Force, b.tags, f.Borders().Footer)
	if err != nil {
		log.Error("failed to resolve tags", "error", err)
		return err
	}

	t.ClearLine(1)
	b.tags = tags

	log.Debug("tags resolved")
	f.Textln(p.Gray.Wrap(b.tags, p.Italic)).Flush()

	return nil
}

// fetchTitleAndDesc fetch and display title and description.
func fetchTitleAndDesc(ctx context.Context, c console, sc metadataScraper, b *bookmarkTemp, log *slog.Logger) {
	log = log.With("stage", "fetch-title-and-desc")

	var (
		f, p       = c.Frame(), c.Palette()
		cyan, gray = p.BrightCyan.Sprint, p.Gray.Sprint
		width      = c.Term().MaxWidth() - len(f.Borders().Row)
	)
	defer f.Flush()

	if b.title != "" {
		log.Debug("using provided title")
		f.MidCln(cyan, padding(cyan("Title"), txt.Shorten(b.title, width)))
		return
	}

	log.Debug("scraping page metadata")

	if err := sc.Start(ctx); err != nil {
		log.Debug("failed to start metadata scraper", "error", err)
	}

	var err error
	b.title, err = sc.Title()
	if err != nil {
		log.Debug("failed to fetch title", "error", err)
	}

	b.desc, err = sc.Desc()
	if err != nil {
		log.Debug("failed to fetch description", "error", err)
	}

	b.favicon, err = sc.Favicon()
	if err != nil {
		log.Debug("failed to fetch favicon", "error", err)
	}

	log.Debug("page metadata fetched",
		"has_title", b.title != "",
		"has_description", b.desc != "",
		"has_favicon", b.favicon != "",
	)

	// title
	f.MidCln(cyan, padding(cyan("Title"), gray(txt.Shorten(b.title, width))))

	// description
	if b.desc != "" {
		y := p.BrightYellow.Sprint
		f.MidCln(y, padding(y("Desc"), gray(txt.Shorten(b.desc, width))))
	}

	// tags
	if b.tags == "" {
		keywords, err := sc.Keywords()
		if err != nil {
			log.Debug("failed to fetch keywords", "error", err)
		} else if keywords != "" {
			b.tags = keywords
			log.Debug("using page keywords")
		}

		// codeberg, gitlab, github
		tags, err := sc.TagsRepo()
		if err != nil {
			log.Debug("failed to fetch repository tags", "error", err)
		} else if len(tags) > 0 {
			b.tags = strings.Join(tags, ",")
			log.Debug("using repository tags", "count", len(tags))
		}
	}
}

// saveNewBookmark asks the user if they want to save the bookmark.
func saveNewBookmark(ctx context.Context, d *deps.Deps, b *bookmark.Bookmark) error {
	r, err := d.Repository()
	if err != nil {
		return err
	}
	app, err := d.Application(ctx)
	if err != nil {
		return err
	}

	log := app.Logger().With("stage", "save-new-bookmark", "url", b.URL)

	if app.Flags.Force {
		log.Debug("force flag enabled, inserting bookmark directly")
		return r.InsertMany(ctx, []*bookmark.Bookmark{b})
	}

	c := d.Console()
	opt, err := c.Choose(ctx, "save bookmark?", []string{"yes", "no", "edit"}, "y")
	if err != nil {
		log.Error("failed to prompt save choice", "error", err)
		return fmt.Errorf("%w", err)
	}

	log = log.With("user_choice", opt)

	switch strings.ToLower(opt) {
	case "no":
		log.Debug("user aborted bookmark save")
		return app.Abort()
	case "edit":
		log.Debug("user chose to edit bookmark before saving")
		e := editor.NewBookmarkStrategy().
			WithRepoName(app.DBBaseName()).
			WithAppName(app.Name).
			WithAppVersion(app.Version()).
			WithSpinner(NewSpinner(app.Flags.Color))
		session := editor.NewEditSession().
			WithStrategy(e).
			WithDiffer(c.Differ()).
			WithLogger(app.Logger()).
			WithPersistFunc(func(ctx context.Context, old, fresh *bookmark.Bookmark) error {
				return insertAndAddBookmark(ctx, r, app, fresh)
			})

		return runEditSession(ctx, d, []*bookmark.Bookmark{b}, session)
	default:
		log.Debug("saving bookmark normally")
		return insertAndAddBookmark(ctx, r, app, b)
	}
}

// insertAndAddBookmark inserts a bookmark and applies git add.
func insertAndAddBookmark(ctx context.Context, r bookmarkStore, app *application.App, b *bookmark.Bookmark) error {
	log := app.Logger().With("stage", "insert-and-add-bookmark", "url", b.URL)

	newID, err := r.InsertOne(ctx, b)
	if err != nil {
		log.Error("failed to insert bookmark", "error", err)
		return err
	}

	log = log.With("bookmark_id", newID)

	fresh, err := r.ByID(ctx, int(newID))
	if err != nil {
		log.Error("failed to retrieve inserted bookmark by ID", "error", err)
		return err
	}

	if !app.GitEnabled() {
		log.Debug("git integration disabled, skipping git add")
		return nil
	}

	log.Debug("adding bookmark to git repository")

	sess := app.Session().
		WithConfirmation(true).
		WithValidation(true)

	gm, err := app.Git.Manager()
	if err != nil {
		return err
	}
	gr := gitops.NewRepo(gm, app.DBBaseName(), sess, app.Flags.Color)
	gitops.RegisterHooks(r, app, gm, gr)

	if err := gitops.Add(ctx, gm, gr, fresh); err != nil {
		log.Error("failed to add bookmark to git", "error", err)
		return err
	}

	log.Debug("bookmark successfully inserted and added to git")
	return nil
}

type tagResolver struct {
	store   tagStore
	scraper metadataScraper
	term    tagTerminal
	logger  *slog.Logger
}

func newTagResolver(r tagStore, sc metadataScraper, t tagTerminal, log *slog.Logger) *tagResolver {
	return &tagResolver{
		store:   r,
		scraper: sc,
		term:    t,
		logger:  log.With("cmp", "tag-resolver"),
	}
}

func (tr *tagResolver) resolve(ctx context.Context, force bool, initial, glyph string) (string, error) {
	log := tr.log().With("stage", "resolve")

	if initial != "" {
		log.Debug("using provided tags")
		return bookmark.ParseTags(initial), nil
	}

	if err := tr.scraper.Start(ctx); err != nil {
		log.Debug("failed to start metadata scraper", "error", err)
	}

	keywords, err := tr.scraper.Keywords()
	if err != nil {
		log.Debug("failed to fetch keywords", "error", err)
	} else if keywords != "" {
		log.Debug("using page keywords")
		return bookmark.ParseTags(keywords), nil
	}

	if force {
		log.Debug("using default tags")
		return bookmark.DefaultTag, nil
	}

	tags, err := tr.store.TagsCounter(ctx)
	if err != nil {
		log.Error("failed to retrieve existing tags", "error", err)
		return "", err
	}

	log.Debug("retrieved existing tags", "count", len(tags))

	selected, err := tr.term.ChooseTags(ctx, glyph+padding("Tags", ""), tags)
	if err != nil {
		log.Error("failed to choose tags", "error", err)
		return "", err
	}

	log.Debug("tags selected")

	return bookmark.ParseTags(selected), nil
}

func (tr *tagResolver) log() *slog.Logger {
	if tr.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return tr.logger
}
