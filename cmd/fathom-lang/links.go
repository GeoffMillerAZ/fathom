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
	"path"
	"slices"
	"strconv"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type linkSkip = view.TreeSkip

type linksReport struct {
	SchemaVersion int         `json:"schema_version"`
	Links         []view.Link `json:"links"`
	FilesRead     int         `json:"files_read"`
	Skipped       []linkSkip  `json:"skipped"`
}

type linkLimits struct {
	entries, files   int
	bytes, fileBytes int64
}

const linksDeadline = 30 * time.Second

func defaultTreeLimits() linkLimits {
	return linkLimits{entries: 16384, files: 4096, bytes: 64 << 20, fileBytes: lang.DefaultMaxFileBytes}
}

func cmdLinks(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("links", flag.ContinueOnError)
	root := flags.String("root", ".", "repository root")
	family := flags.String("family", "", "only emit links from one implemented dialect")
	child := flags.Bool("supervised-child", false, "read bounded source bytes from the parent (internal)")
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process (internal)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("links takes no PATH")}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	if *child {
		return serveLinksChild(ctx, memory, in, out)
	}
	families := view.LinkFamilies()
	if *family != "" && !slices.Contains(families, *family) {
		return usageError{fmt.Errorf("links family %q: choose one of %v", *family, families)}
	}
	repo, err := os.OpenRoot(*root)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return fmt.Errorf("opening links root: %w", err)
	}
	defer repo.Close()
	ctx, stop := supervisedInterrupt(ctx)
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	results, skipped, filesRead := readTreeFiles(ctx, repo, defaultTreeLimits(), memory)
	stop()
	links := view.Links(results)
	if *family != "" {
		links = slices.DeleteFunc(links, func(link view.Link) bool { return link.Family != *family })
	}
	report := linksReport{SchemaVersion: schemaVersion, Links: links, FilesRead: filesRead, Skipped: skipped}
	if err := writeJSON(out, report); err != nil {
		return err
	}
	return treeReadExit(report.Skipped, "links tree read incomplete; see skipped paths")
}

func treeReadExit(skippedPaths []linkSkip, message string) error {
	for _, skipped := range skippedPaths {
		switch skipped.Reason {
		case "vcs-metadata", lang.SkipBinary, lang.SkipGenerated, lang.SkipUnclassified:
		default:
			return errors.New(message)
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
	return serveChild(ctx, memory, in, out, func(header childHeader) (func(context.Context, string) (fileResult, error), func(), error) {
		reader, err := lang.New()
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, request string) (fileResult, error) {
			var src linkSource
			if err := json.Unmarshal([]byte(request), &src); err != nil || !fs.ValidPath(src.Path) ||
				len(src.Src) > lang.DefaultMaxFileBytes {
				return fileResult{}, errors.New("invalid supervised links input")
			}
			if beforeRead != nil {
				beforeRead(src.Path)
			}
			result, err := reader.Extract(ctx, lang.File{Path: src.Path, Src: src.Src, Siblings: header.Siblings})
			return fileResult{Path: src.Path, Result: &result}, err
		}
		return read, func() { reader.Close() }, nil
	})
}

func readTreeFiles(ctx context.Context, repo *os.Root, limits linkLimits, memory uint64) ([]view.FileResult, []linkSkip, int) {
	paths, skipped := inventoryLinks(ctx, repo.FS(), limits.entries)
	return readTreeFilesFrom(ctx, repo, paths, skipped, limits, memory)
}

func newTreeSupervisor(memory uint64, siblings []string) supervisor[*lang.Result] {
	return supervisor[*lang.Result]{
		deadline: linksDeadline, memory: memory, sibs: siblings,
		task: task[*lang.Result]{
			childArgs: func(_ string, memory uint64) []string {
				return []string{"links", "-supervised-child", "-max-memory", strconv.FormatUint(memory, 10)}
			},
			killed: killedResult, abandoned: abandoned,
		},
	}
}

// readTreeFilesFrom reads the files of an inventory the caller already took.
func readTreeFilesFrom(ctx context.Context, repo *os.Root, paths []string, skipped []linkSkip, limits linkLimits, memory uint64) ([]view.FileResult, []linkSkip, int) {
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
			result, reason = readLinkResult(ctx, repo, name, &budget, &sup)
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

func readLinkResult(ctx context.Context, repo *os.Root, name string, budget *linkByteBudget, sup *supervisor[*lang.Result]) (*lang.Result, string) {
	src, err := budget.readFile(repo, name)
	switch {
	case ctx.Err() != nil:
		return nil, treeContextReason(ctx)
	case errors.Is(err, errLinksByteLimit):
		return nil, "byte-limit"
	case errors.Is(err, errPathFilterSize):
		return nil, "file-byte-limit"
	case err != nil:
		return nil, "unreadable"
	}
	request, err := json.Marshal(linkSource{Path: name, Src: src})
	if err != nil {
		return nil, "unreadable"
	}
	entry, err := sup.readInput(ctx, string(request), name)
	if err != nil && ctx.Err() != nil {
		return nil, treeContextReason(ctx)
	}
	return linkReadReason(entry, err)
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

// inventoryLinks lists regular files in lexical order. The entry cap covers
// directories as well as files. A capped inventory is refused whole because
// directory enumeration order may differ between filesystems.
func inventoryLinks(ctx context.Context, tree fs.FS, maxEntries int) ([]string, []linkSkip) {
	paths := []string{}
	skipped := []linkSkip{}
	dirs := []string{"."}
	visited := 0
	for len(dirs) > 0 {
		if ctx.Err() != nil {
			return nil, []linkSkip{{Path: ".", Reason: treeContextReason(ctx), Subtree: true}}
		}
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		file, err := tree.Open(dir)
		if err != nil {
			skipped = append(skipped, linkSkip{Path: dir, Reason: "unreadable", Subtree: true})
			continue
		}
		entries, ok := file.(fs.ReadDirFile)
		if !ok {
			file.Close()
			skipped = append(skipped, linkSkip{Path: dir, Reason: "unreadable", Subtree: true})
			continue
		}
		for {
			if ctx.Err() != nil {
				file.Close()
				return nil, []linkSkip{{Path: ".", Reason: treeContextReason(ctx), Subtree: true}}
			}
			batch, err := entries.ReadDir(min(128, maxEntries-visited+1))
			visited += len(batch)
			if visited > maxEntries {
				file.Close()
				return nil, []linkSkip{{Path: ".", Reason: "inventory-limit", Subtree: true}}
			}
			for _, entry := range batch {
				name := path.Join(dir, entry.Name())
				switch {
				case pathFilterVCSPath(name):
					skipped = append(skipped, linkSkip{Path: name, Reason: "vcs-metadata", Subtree: entry.IsDir()})
				case entry.IsDir():
					dirs = append(dirs, name)
				case entry.Type().IsRegular():
					paths = append(paths, name)
				default:
					skipped = append(skipped, linkSkip{Path: name, Reason: "not-regular"})
				}
			}
			if err != nil || len(batch) == 0 {
				if err != io.EOF {
					skipped = append(skipped, linkSkip{Path: dir, Reason: "unreadable", Subtree: true})
				}
				break
			}
		}
		file.Close()
	}
	slices.Sort(paths)
	slices.SortFunc(skipped, func(a, b linkSkip) int { return cmp.Compare(a.Path, b.Path) })
	return paths, skipped
}
