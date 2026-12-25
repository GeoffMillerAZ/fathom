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
	// Joins is sent only when it holds body token counts, which the rename
	// trace of treedelta reads.
	Joins *lang.Joins `json:"joins,omitempty"`
}

func linkChildEntry(path string, r *lang.Result) entry[*linkChildResult] {
	if r == nil {
		return entry[*linkChildResult]{Path: path}
	}
	sent := &linkChildResult{Result: *r, MarkdownLinks: r.MarkdownLinks, MarkdownImages: r.MarkdownImages}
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
	return &r
}

type linksReport struct {
	SchemaVersion int         `json:"schema_version"`
	Links         []view.Link `json:"links"`
	FilesRead     int         `json:"files_read"`
	Skipped       []linkSkip  `json:"skipped"`
	// MarkdownImages counts the image destinations, which are not joined.
	MarkdownImages int `json:"markdown_images,omitempty"`
}

type linkLimits struct {
	entries, files   int
	bytes, fileBytes int64
	deadline         time.Duration
}

var linksDeadline = lang.DefaultTreeBounds().Deadline

func cmdLinks(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("links", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "repository root")
	family := flags.String("family", "", "only emit links of one implemented family (provisional)")
	child := flags.Bool("supervised-child", false, "read bounded source bytes from the parent (internal)")
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process (internal)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx = bounds(ctx)
	if flags.NArg() != 0 {
		return usageError{errors.New("links takes no PATH")}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	if *child {
		return serveLinksChild(ctx, memory, in, unredacted(out))
	}
	families := view.LinkFamilies()
	if *family != "" && !slices.Contains(families, *family) {
		return usageError{fmt.Errorf("links family %q: choose one of %v", *family, families)}
	}
	repo, err := os.OpenRoot(*root)
	if err != nil {
		return fmt.Errorf("opening links root: %w", lang.PublicReadError(*root, err))
	}
	defer repo.Close()
	ctx, stop := supervisedInterrupt(ctx)
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	results, skipped, filesRead := readTreeFiles(ctx, repo, treeLimits(ctx), memory)
	stop()
	links := view.TreeLinks(results)
	if *family != "" {
		links = slices.DeleteFunc(links, func(link view.Link) bool { return link.Family != *family })
	}
	report := linksReport{SchemaVersion: schemaVersion, Links: links, FilesRead: filesRead, Skipped: skipped}
	if *family == "" || *family == "markdown" {
		for _, file := range results {
			report.MarkdownImages += file.Result.MarkdownImages
		}
	}
	if err := writeJSON(out, report); err != nil {
		return err
	}
	return treeReadExit(ctx, report.Skipped, "links tree read incomplete; see skipped paths")
}

func treeReadExit(ctx context.Context, skippedPaths []linkSkip, message string) error {
	for _, skipped := range skippedPaths {
		switch skipped.Reason {
		case "vcs-metadata", lang.SkipFolder, lang.SkipBinary, lang.SkipGenerated, lang.SkipUnclassified:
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

func newTreeSupervisor(memory uint64, siblings []string) supervisor[*linkChildResult] {
	return supervisor[*linkChildResult]{
		deadline: linksDeadline, memory: memory, sibs: siblings,
		task: task[*linkChildResult]{
			childArgs: func(_ string, memory uint64) []string {
				return []string{"links", "-supervised-child", "-max-memory", strconv.FormatUint(memory, 10)}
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
	filesRead := 0
	skippedPaths := skipped
	sup := newTreeSupervisor(memory, paths)
	defer sup.kill()
	results := make([]view.FileResult, 0, len(paths))
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}
	for i, name := range paths {
		var result *lang.Result
		var reason string
		file := view.FileResult{Path: name}
		switch {
		case ctx.Err() != nil:
			reason = treeContextReason(ctx)
		case i >= limits.files:
			reason = "file-limit"
		case budget.remaining == 0:
			reason = "byte-limit"
		default:
			result, file.Src, reason = readLoadedResult(ctx, load, name, &budget, &sup)
		}
		if result == nil {
			file.Err = reason
		} else {
			file.Result = *result
			filesRead++
		}
		if reason != "" {
			skippedPaths = append(skippedPaths, linkSkip{Path: name, Reason: reason})
		}
		results = append(results, file)
	}
	for _, skip := range skipped {
		results = append(results, view.FileResult{Path: skip.Path, Err: skip.Reason})
	}
	slices.SortFunc(results, func(a, b view.FileResult) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(skippedPaths, func(a, b linkSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	return results, skippedPaths, filesRead
}

func readLinkResult(ctx context.Context, repo *os.Root, name string, budget *linkByteBudget, sup *supervisor[*linkChildResult]) (*lang.Result, []byte, string) {
	load := func(b *linkByteBudget, name string) ([]byte, error) { return b.readFile(repo, name) }
	return readLoadedResult(ctx, load, name, budget, sup)
}

func readLoadedResult(ctx context.Context, load loadFile, name string, budget *linkByteBudget, sup *supervisor[*linkChildResult]) (*lang.Result, []byte, string) {
	src, err := load(budget, name)
	switch {
	case ctx.Err() != nil:
		return nil, nil, treeContextReason(ctx)
	case errors.Is(err, errLinksByteLimit):
		return nil, nil, "byte-limit"
	case errors.Is(err, errPathFilterSize):
		return nil, nil, "file-byte-limit"
	case err != nil:
		return nil, nil, "unreadable"
	}
	src = view.WithoutByteOrderMark(name, src)
	request, err := json.Marshal(linkSource{Path: name, Src: src})
	if err != nil {
		return nil, nil, "unreadable"
	}
	entry, err := sup.readInput(ctx, string(request), name)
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
	case entry.Result.Incomplete:
		return entry.Result, "unreadable"
	default:
		return entry.Result, entry.Result.Skipped
	}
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
