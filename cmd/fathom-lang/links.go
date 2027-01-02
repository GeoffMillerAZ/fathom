package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type linkSkip = view.TreeSkip

// linkChildResult is what the links child sends: the result and the fields
// its JSON form leaves out.
type linkChildResult struct {
	lang.Result
	MarkdownLinks  []lang.MarkdownLink `json:"markdown_links,omitempty"`
	MarkdownImages int                 `json:"markdown_images,omitempty"`
	// MarkdownAnchors keeps an empty list apart from nil, which is unread.
	MarkdownAnchors []string `json:"markdown_anchors"`
	// Joins is sent only when it holds body token counts, which the rename
	// trace of treedelta reads.
	Joins *lang.Joins `json:"joins,omitempty"`
}

func linkChildEntry(path string, r *lang.Result) entry[*linkChildResult] {
	if r == nil {
		return entry[*linkChildResult]{Path: path}
	}
	sent := &linkChildResult{Result: *r, MarkdownLinks: r.MarkdownLinks, MarkdownImages: r.MarkdownImages, MarkdownAnchors: r.MarkdownAnchors}
	if r.Joins != nil && len(r.Joins.BodyTokenCounts) > 0 {
		sent.Joins = r.Joins
	}
	return entry[*linkChildResult]{Path: path, Result: sent}
}

func (e *linkChildResult) result() *lang.Result {
	if e == nil {
		return nil
	}
	r := e.Result
	r.MarkdownLinks, r.MarkdownImages, r.Joins = e.MarkdownLinks, e.MarkdownImages, e.Joins
	r.MarkdownAnchors = e.MarkdownAnchors
	return &r
}

type linksReport struct {
	SchemaVersion int         `json:"schema_version"`
	Links         []view.Link `json:"links"`
	FilesRead     int         `json:"files_read"`
	Skipped       []linksSkip `json:"skipped"`
	// Undecided counts the unknown links. Only -broken sets it.
	Undecided []linksUndecided `json:"undecided,omitzero"`
	// MarkdownImages counts the image destinations, which are not joined.
	MarkdownImages int `json:"markdown_images,omitempty"`
}

type linksBriefReport struct {
	SchemaVersion  int              `json:"schema_version"`
	Brief          bool             `json:"brief"`
	Links          []view.Link      `json:"links"`
	FilesRead      int              `json:"files_read"`
	SkippedCounts  []briefSkip      `json:"skipped_counts"`
	Undecided      []linksUndecided `json:"undecided,omitzero"`
	MarkdownImages int              `json:"markdown_images,omitempty"`
}

// briefLinks is report with its skipped paths counted by side and reason.
func briefLinks(report linksReport) linksBriefReport {
	out := linksBriefReport{
		SchemaVersion: report.SchemaVersion, Brief: true, Links: report.Links, FilesRead: report.FilesRead,
		SkippedCounts: []briefSkip{}, Undecided: report.Undecided, MarkdownImages: report.MarkdownImages,
	}
	for _, side := range []string{"", "new", "old"} {
		var skipped []linkSkip
		for _, s := range report.Skipped {
			if s.Side == side {
				skipped = append(skipped, s.linkSkip)
			}
		}
		for _, count := range briefTreeSkips(treeSkipDisplay(skipped)) {
			count.Side = side
			out.SkippedCounts = append(out.SkippedCounts, count)
		}
	}
	return out
}

// linksSkip is a skipped path. Side is old or new with -base, else empty.
type linksSkip struct {
	linkSkip
	Side string `json:"side,omitempty"`
}

type linksUndecided struct {
	Family string `json:"family"`
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

// errLinksUnread is exit 3: nothing is listed, but not every file was read.
var errLinksUnread = errors.New("no missing reference found, but the links tree read is incomplete; see skipped paths")

type linkLimits struct {
	entries, files   int
	bytes, fileBytes int64
	deadline         time.Duration
}

var linksDeadline = lang.DefaultTreeBounds().Deadline

func cmdLinks(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("links", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	jobs := treeJobsFlag(flags)
	root := flags.String("root", ".", "repository root")
	family := flags.String("family", "", "only emit links of one implemented family (provisional)")
	broken := flags.Bool("broken", false, "list only missing references; exit 1 when one is listed, 3 when a file was not read (provisional)")
	sarif := flags.Bool("sarif", false, "print SARIF 2.1.0, with -broken (provisional)")
	base := flags.String("base", "", "with -broken, list only what is not missing in this old tree (provisional)")
	brief := flags.Bool("brief", false, "count the skipped paths by reason (provisional)")
	child := flags.Bool("supervised-child", false, "read bounded source bytes from the parent (internal)")
	moduleSize := moduleFlag(flags)
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process (internal)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	ctx = jobs(ctx)
	if flags.NArg() != 0 {
		return usageError{errors.New("links takes no PATH")}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	ctx, err = configureModule(ctx, flags, *moduleSize, memory, lang.DefaultReadDeadline)
	if err != nil {
		return err
	}
	if *child {
		return serveLinksChild(ctx, memory, in, unredacted(out))
	}
	if !*broken && (*sarif || *base != "") {
		return usageError{errors.New("links -sarif and -base need -broken")}
	}
	if *brief && *sarif {
		return usageError{errors.New("links -brief has no SARIF form")}
	}
	families := view.LinkFamilies()
	if *family != "" && !slices.Contains(families, *family) {
		return usageError{fmt.Errorf("links family %q: choose one of %v", *family, families)}
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	var reading provenanceRead
	if *sarif {
		sources := []provenanceSource{{dir: *root}}
		if *base != "" {
			sources = []provenanceSource{{name: "old", dir: *base}, {name: "new", dir: *root}}
		}
		reading = beginProvenance(ctx, sources...)
	}
	tree, err := readLinksTree(ctx, *root, *family, memory)
	if err != nil {
		return err
	}
	var old linksTree
	if *base != "" {
		if old, err = readLinksTree(ctx, *base, *family, memory); err != nil {
			return err
		}
	}
	var header *provenance
	if *sarif {
		if header, err = reading.finish(ctx, flags); err != nil {
			return err
		}
	}
	stop()
	report := linksReport{SchemaVersion: schemaVersion, Links: tree.links, FilesRead: tree.filesRead, Skipped: []linksSkip{}}
	if *family == "" || *family == "markdown" {
		for _, file := range tree.results {
			report.MarkdownImages += file.Result.MarkdownImages
		}
	}
	var unread []linksSkip
	for _, side := range []struct {
		name string
		tree linksTree
	}{{"new", tree}, {"old", old}} {
		name := side.name
		if *base == "" {
			name = ""
		}
		for _, skip := range side.tree.skipped {
			report.Skipped = append(report.Skipped, linksSkip{skip, name})
		}
		for _, skip := range side.tree.unread {
			unread = append(unread, linksSkip{skip, name})
		}
	}
	write := func() error {
		if *brief {
			return writeDocument(out, "links-brief", briefLinks(report))
		}
		return writeDocument(out, "links", report)
	}
	if !*broken {
		if err := write(); err != nil {
			return err
		}
		return treeReadExit(ctx, tree.skipped, "links tree read incomplete; see skipped paths")
	}
	report.Undecided = countUndecided(tree.links)
	// With no -base the old tree has no links, so every missing one is new.
	report.Links = view.NewlyMissing(old.links, tree.links)
	if *sarif {
		err = writeVerbSARIF(out, "links", header, linksSARIF(report.Links, unread))
	} else {
		err = write()
	}
	switch {
	case err != nil:
		return err
	case len(report.Links) > 0:
		return fmt.Errorf("links found %d missing references", len(report.Links))
	case len(unread) > 0:
		var skipped []linkSkip
		for _, skip := range unread {
			skipped = append(skipped, skip.linkSkip)
		}
		return fmt.Errorf("%w%s", errLinksUnread, stoppedBy(ctx, skipped))
	}
	return nil
}

// linksTree is one tree's read. Unread lists the skipped paths that keep
// -broken from stating that nothing is missing.
type linksTree struct {
	results         []view.FileResult
	links           []view.Link
	skipped, unread []linkSkip
	filesRead       int
}

func readLinksTree(ctx context.Context, root, family string, memory uint64) (linksTree, error) {
	repo, err := os.OpenRoot(root)
	if err != nil {
		return linksTree{}, fmt.Errorf("opening links root: %w", lang.PublicReadError(root, err))
	}
	defer repo.Close()
	var t linksTree
	t.results, t.skipped, t.filesRead = readTreeFiles(ctx, repo, treeLimits(ctx), memory)
	t.links = view.TreeLinksWith(t.results, family)
	if family != "" {
		t.links = slices.DeleteFunc(t.links, func(link view.Link) bool { return link.Family != family })
	}
	for _, skip := range t.skipped {
		switch skip.Reason {
		case "vcs-metadata", lang.SkipFolder, lang.SkipBinary, lang.SkipGenerated, lang.SkipUnclassified:
			continue
		case "not-regular":
			// A symlink's target is read under its own path.
			if info, err := repo.Lstat(skip.Path); err == nil && info.Mode()&fs.ModeSymlink != 0 {
				continue
			}
		}
		t.unread = append(t.unread, skip)
	}
	return t, nil
}

func countUndecided(links []view.Link) []linksUndecided {
	counts := map[linksUndecided]int{}
	for _, l := range links {
		if l.Status == "unknown" {
			counts[linksUndecided{Family: l.Family, Reason: l.Reason}]++
		}
	}
	out := []linksUndecided{}
	for key, n := range counts {
		key.Count = n
		out = append(out, key)
	}
	slices.SortFunc(out, func(a, b linksUndecided) int {
		return cmp.Or(cmp.Compare(a.Family, b.Family), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

func treeReadExit(ctx context.Context, skippedPaths []linkSkip, message string) error {
	for _, skipped := range skippedPaths {
		switch skipped.Reason {
		case "vcs-metadata", "no-go-file", lang.SkipFolder, lang.SkipBinary, lang.SkipGenerated, lang.SkipUnclassified:
		default:
			return errors.New(message + stoppedBy(ctx, skippedPaths))
		}
	}
	return nil
}

func treeContextReason(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.Canceled) {
		return "canceled"
	}
	return "time-limit"
}

type linkSource struct {
	Path string
	Src  []byte
}

func serveLinksChild(ctx context.Context, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(header childHeader) (func(context.Context, string) (entry[*linkChildResult], error), func(), error) {
		reader, err := lang.New()
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, request string) (entry[*linkChildResult], error) {
			var src linkSource
			if err := json.Unmarshal([]byte(request), &src); err != nil || !fs.ValidPath(src.Path) ||
				len(src.Src) > lang.DefaultMaxFileBytes {
				return entry[*linkChildResult]{}, errors.New("invalid supervised links input")
			}
			if beforeRead != nil {
				beforeRead(src.Path)
			}
			result, err := reader.Extract(ctx, lang.File{Path: src.Path, Src: src.Src, Siblings: header.Siblings})
			return linkChildEntry(src.Path, &result), err
		}
		return read, func() { reader.Close() }, nil
	})
}

func readTreeFiles(ctx context.Context, repo *os.Root, limits linkLimits, memory uint64) ([]view.FileResult, []linkSkip, int) {
	paths, skipped := inventoryLinks(ctx, repo.FS(), limits.entries)
	return readTreeFilesFrom(ctx, repo, paths, skipped, limits, memory)
}

func newTreeSupervisor(ctx context.Context, memory uint64, siblings []string) supervisor[*linkChildResult] {
	deadline := linksDeadline
	if ctx.Value(moduleBudgetKey{}) != nil {
		deadline = min(deadline, lang.DefaultReadDeadline)
	}
	return supervisor[*linkChildResult]{
		deadline: deadline, memory: memory, sibs: siblings,
		task: task[*linkChildResult]{
			childArgs: func(_ string, memory uint64) []string {
				args := []string{"links", "-supervised-child", "-max-memory", strconv.FormatUint(memory, 10)}
				if dir := treeResultCache(ctx); dir != "" {
					args = append(args, "-result-cache", dir)
				}
				return args
			},
			killed: func(path, why string) entry[*linkChildResult] {
				return linkChildEntry(path, killedResult(path, why).Result)
			},
			abandoned: func(e entry[*linkChildResult]) bool {
				return abandoned(fileResult{Path: e.Path, Result: e.Result.result()})
			},
		},
	}
}

// readTreeFilesFrom reads the files of an inventory the caller already took.
func readTreeFilesFrom(ctx context.Context, repo *os.Root, paths []string, skipped []linkSkip, limits linkLimits, memory uint64) ([]view.FileResult, []linkSkip, int) {
	load := func(b *linkByteBudget, name string) ([]byte, error) { return b.readFile(repo, name) }
	return readTreeFilesWith(ctx, load, paths, skipped, limits, memory)
}

// loadFile reads one regular file of a tree within the byte budget.
type loadFile func(*linkByteBudget, string) ([]byte, error)

func readTreeFilesWith(ctx context.Context, load loadFile, paths []string, skipped []linkSkip, limits linkLimits, memory uint64) ([]view.FileResult, []linkSkip, int) {
	if len(paths) == 0 {
		return nil, skipped, 0
	}
	jobs := min(treeJobs(ctx), len(paths))
	children := parallelTreeRead(ctx, jobs, memory)
	defer children.close()
	ask := func(request, name string) (entry[*linkChildResult], error) {
		return children.read(paths, request, name)
	}
	results := make([]view.FileResult, len(paths))
	reasons := make([]string, len(paths))
	read := make([]bool, len(paths))
	store := func(i int, result *lang.Result, src []byte, reason string) {
		file := view.FileResult{Path: paths[i], Src: src}
		if result == nil {
			file.Err = reason
		} else {
			file.Result, read[i] = *result, true
		}
		results[i], reasons[i] = file, reason
	}
	type job struct {
		index   int
		src     []byte
		request string
	}
	// The workers and the queue hold at most 2*jobs loaded sources.
	queue := make(chan job, jobs-1)
	var workers sync.WaitGroup
	for range jobs {
		workers.Go(func() {
			for j := range queue {
				result, src, reason := parseLoaded(ctx, ask, paths[j.index], j.src, j.request)
				store(j.index, result, src, reason)
			}
		})
	}
	// Files are admitted here, in path order, so a limit cuts at the same file whatever jobs is.
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}
	for i, name := range paths {
		var reason string
		switch {
		case ctx.Err() != nil:
			reason = treeContextReason(ctx)
		case i >= limits.files:
			reason = "file-limit"
		case budget.remaining == 0:
			reason = "byte-limit"
		default:
			var src []byte
			var request string
			if src, request, reason = loadRequest(ctx, load, name, &budget); reason == "" {
				queue <- job{i, src, request}
				continue
			}
		}
		store(i, nil, nil, reason)
	}
	close(queue)
	workers.Wait()
	filesRead := 0
	skippedPaths := skipped
	for i, name := range paths {
		if read[i] {
			filesRead++
		}
		if reasons[i] != "" {
			skippedPaths = append(skippedPaths, linkSkip{Path: name, Reason: reasons[i]})
		}
	}
	for _, skip := range skipped {
		results = append(results, view.FileResult{Path: skip.Path, Err: skip.Reason})
	}
	slices.SortFunc(results, func(a, b view.FileResult) int { return cmp.Compare(a.Path, b.Path) })
	loadNamedSources(ctx, load, results, limits)
	slices.SortFunc(skippedPaths, func(a, b linkSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	return results, skippedPaths, filesRead
}

// loadNamedSources gives back the bytes of the files that are read for what
// names them, not for their own names. results is sorted by path. The bytes
// were counted against the limits when the file was first read.
func loadNamedSources(ctx context.Context, load loadFile, results []view.FileResult, limits linkLimits) {
	tried := map[string]bool{}
	for more := true; more && ctx.Err() == nil; {
		more = false
		for _, name := range view.AnsibleUnread(results) {
			i, found := slices.BinarySearchFunc(results, name, func(f view.FileResult, name string) int { return cmp.Compare(f.Path, name) })
			if !found || tried[name] {
				continue
			}
			tried[name], more = true, true
			budget := linkByteBudget{remaining: limits.fileBytes, perFile: limits.fileBytes}
			if src, err := load(&budget, name); err == nil {
				results[i].Src = view.WithoutByteOrderMark(name, src)
			}
		}
	}
}

func readLinkResult(ctx context.Context, repo *os.Root, name string, budget *linkByteBudget, sup *supervisor[*linkChildResult]) (*lang.Result, []byte, string) {
	load := func(b *linkByteBudget, name string) ([]byte, error) { return b.readFile(repo, name) }
	return readLoadedResult(ctx, load, name, budget, sup)
}

func readLoadedResult(ctx context.Context, load loadFile, name string, budget *linkByteBudget, sup *supervisor[*linkChildResult]) (*lang.Result, []byte, string) {
	src, request, reason := loadRequest(ctx, load, name, budget)
	if reason != "" {
		return nil, nil, reason
	}
	ask := func(request, name string) (entry[*linkChildResult], error) { return sup.readInput(ctx, request, name) }
	return parseLoaded(ctx, ask, name, src, request)
}

// loadRequest loads one file and makes the child's request for it, or says why it cannot.
func loadRequest(ctx context.Context, load loadFile, name string, budget *linkByteBudget) ([]byte, string, string) {
	src, err := load(budget, name)
	switch {
	case ctx.Err() != nil:
		return nil, "", treeContextReason(ctx)
	case errors.Is(err, errLinksByteLimit):
		return nil, "", "byte-limit"
	case errors.Is(err, errPathFilterSize):
		return nil, "", "file-byte-limit"
	case err != nil:
		return nil, "", "unreadable"
	}
	src = view.WithoutByteOrderMark(name, src)
	request, err := json.Marshal(linkSource{Path: name, Src: src})
	if err != nil {
		return nil, "", "unreadable"
	}
	return src, string(request), ""
}

// parseLoaded has a child read one loaded file.
func parseLoaded(ctx context.Context, ask func(request, name string) (entry[*linkChildResult], error),
	name string, src []byte, request string) (*lang.Result, []byte, string) {
	entry, err := ask(request, name)
	if err != nil && ctx.Err() != nil {
		return nil, nil, treeContextReason(ctx)
	}
	result, reason := linkReadReason(fileResult{Path: entry.Path, Error: entry.Error, Result: entry.Result.result()}, err)
	if !view.NeedsSource(name) {
		src = nil
	}
	return result, src, reason
}

// linkReadReason is the result a tree read keeps for one supervised read and the reason it lists the path under
// skipped, "" when the file was read.
func linkReadReason(entry fileResult, err error) (*lang.Result, string) {
	switch {
	case err != nil || entry.Error != "" || entry.Result == nil:
		return nil, "unreadable"
	case entry.Result.Skipped == lang.SkipDeadline:
		return entry.Result, lang.SkipDeadline
	case entry.Result.Incomplete && !noRootObject(*entry.Result):
		return entry.Result, "unreadable"
	default:
		return entry.Result, entry.Result.Skipped
	}
}

// noRootObject reports a generic JSON file whose only gap is a root that is no object. It has no keys, so a line of
// it is unknown, but the file was read.
func noRootObject(r lang.Result) bool {
	return r.Dialect == "generic-json" && slices.Equal(r.Notes, []string{"incomplete: json decode: the root is not an object"})
}

var errLinksByteLimit = errors.New("tree exceeds byte budget")

type linkByteBudget struct {
	remaining, perFile int64
}

func (b *linkByteBudget) readFile(repo *os.Root, name string) ([]byte, error) {
	f, err := openCheckoutFile(repo, name, min(b.remaining, b.perFile))
	if err != nil {
		if errors.Is(err, errPathFilterSize) && b.remaining < b.perFile {
			return nil, errLinksByteLimit
		}
		return nil, err
	}
	defer f.Close()
	return b.read(f, func() (int64, error) {
		info, err := f.Stat()
		if err != nil {
			return 0, err
		}
		return info.Size(), nil
	})
}

// read charges bytes even if a growing file or a read failure discards them.
// A growth probe fits inside the remaining budget. At the exact tree limit,
// a second stat checks for growth without consuming another byte.
func (b *linkByteBudget) read(r io.Reader, size func() (int64, error)) ([]byte, error) {
	allowance := min(b.remaining, b.perFile+1)
	raw, err := io.ReadAll(io.LimitReader(r, allowance))
	n := int64(len(raw))
	b.remaining -= n
	if err != nil {
		return nil, err
	}
	if n > b.perFile {
		return nil, errPathFilterSize
	}
	if n == allowance {
		total, err := size()
		if err != nil {
			return nil, err
		}
		if total > n {
			return nil, errLinksByteLimit
		}
	}
	return raw, nil
}

func inventoryLinks(ctx context.Context, tree fs.FS, maxEntries int) ([]string, []linkSkip) {
	return compose.Inventory(ctx, tree, maxEntries)
}
