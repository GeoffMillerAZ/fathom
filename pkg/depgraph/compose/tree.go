package compose

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The helpers below mirror the ones cmd/fathom-lang keeps for its other verbs.

// maxWalk bounds the entries one rollup walk visits.
const maxWalk = 200000

func treeContextReason(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.Canceled) {
		return "canceled"
	}
	return "time-limit"
}

// Inventory lists regular files in lexical order. The entry cap covers
// directories as well as files. A capped inventory is refused whole because
// directory enumeration order may differ between filesystems.
func Inventory(ctx context.Context, tree fs.FS, maxEntries int) ([]string, []view.TreeSkip) {
	paths := []string{}
	skipped := []view.TreeSkip{}
	dirs := []string{"."}
	visited := 0
	ignored := lang.SkippedFolders(ctx, pathrules.IgnoredDirs(tree))
	for len(dirs) > 0 {
		if ctx.Err() != nil {
			return nil, []view.TreeSkip{{Path: ".", Reason: treeContextReason(ctx), Subtree: true}}
		}
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		file, err := tree.Open(dir)
		if err != nil {
			skipped = append(skipped, view.TreeSkip{Path: dir, Reason: "unreadable", Subtree: true})
			continue
		}
		entries, ok := file.(fs.ReadDirFile)
		if !ok {
			file.Close()
			skipped = append(skipped, view.TreeSkip{Path: dir, Reason: "unreadable", Subtree: true})
			continue
		}
		for {
			if ctx.Err() != nil {
				file.Close()
				return nil, []view.TreeSkip{{Path: ".", Reason: treeContextReason(ctx), Subtree: true}}
			}
			batch, err := entries.ReadDir(min(128, maxEntries-visited+1))
			visited += len(batch)
			if visited > maxEntries {
				file.Close()
				return nil, []view.TreeSkip{{Path: ".", Reason: "inventory-limit", Subtree: true}}
			}
			for _, entry := range batch {
				name := path.Join(dir, entry.Name())
				switch {
				case vcsPath(name):
					skipped = append(skipped, view.TreeSkip{Path: name, Reason: "vcs-metadata", Subtree: entry.IsDir()})
				case entry.IsDir() && ignored(name):
					skipped = append(skipped, view.TreeSkip{Path: name, Reason: lang.SkipFolder, Subtree: true})
				case entry.IsDir():
					dirs = append(dirs, name)
				case entry.Type().IsRegular():
					paths = append(paths, name)
				default:
					skipped = append(skipped, view.TreeSkip{Path: name, Reason: "not-regular"})
				}
			}
			if err != nil || len(batch) == 0 {
				if err != io.EOF {
					skipped = append(skipped, view.TreeSkip{Path: dir, Reason: "unreadable", Subtree: true})
				}
				break
			}
		}
		file.Close()
	}
	slices.Sort(paths)
	slices.SortFunc(skipped, func(a, b view.TreeSkip) int { return cmp.Compare(a.Path, b.Path) })
	return paths, skipped
}

func vcsPath(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		switch part {
		case ".git", ".hg", ".svn", ".bzr":
			return true
		}
	}
	return false
}

// Use the same checkout view for discovery and the dependency reader's
// resolution probes. Hiding VCS entries only during discovery would still
// allow an import or an embed to read administrative files.
type checkoutFS struct{ root *os.Root }

func (view checkoutFS) Open(name string) (fs.File, error) {
	if vcsPath(name) {
		return nil, fs.ErrNotExist
	}
	file, err := view.root.FS().Open(name)
	if dir, ok := file.(fs.ReadDirFile); ok && err == nil {
		return checkoutDir{dir}, nil
	}
	return file, err
}

func (view checkoutFS) Lstat(name string) (fs.FileInfo, error) {
	if vcsPath(name) {
		return nil, fs.ErrNotExist
	}
	return view.root.Lstat(name)
}

type checkoutDir struct{ fs.ReadDirFile }

func (dir checkoutDir) ReadDir(n int) ([]fs.DirEntry, error) {
	for {
		entries, err := dir.ReadDirFile.ReadDir(n)
		entries = slices.DeleteFunc(entries, func(entry fs.DirEntry) bool {
			return vcsPath(entry.Name())
		})
		if len(entries) > 0 || err != nil || n <= 0 {
			return entries, err
		}
	}
}

var errFileSize = errors.New("file exceeds limit")

func readFile(repo *os.Root, name string, limit int64) ([]byte, error) {
	file, err := openCheckoutFile(repo, name, limit)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	src, err := io.ReadAll(io.LimitReader(file, limit+1))
	if int64(len(src)) > limit {
		return nil, errFileSize
	}
	return src, err
}

func openCheckoutFile(repo *os.Root, name string, limit int64) (*os.File, error) {
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		info, err := repo.Lstat(parent)
		if err != nil || !info.IsDir() {
			return nil, errors.New("expected a real checkout directory")
		}
	}
	info, err := repo.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("expected regular checkout file")
	}
	if info.Size() > limit {
		return nil, errFileSize
	}
	return repo.Open(name)
}

// validInventoryPath admits a tracked inventory path as literal data (LX-63).
func validInventoryPath(name string) bool {
	return name != "." && len(name) <= 512 && fs.ValidPath(name) && utf8.ValidString(name) &&
		strings.IndexFunc(name, unicode.IsControl) < 0 && !vcsPath(name)
}
