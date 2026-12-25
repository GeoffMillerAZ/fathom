package deps

import (
	"context"
	"io/fs"
	"path"
	"strings"
)

// pythonAbsenceSuffixes is L by last suffix. Measured: every entry of
// importlib.machinery.all_suffixes() on linux CPython 3.11, 3.12, 3.13 and
// 3.14 ends in .py, .pyc or .so (LX-62 reading, B4). Taken from CPython's
// source without a run: the darwin lists (.py, .pyc, .so) and the Windows
// additions .pyw and .pyd. LX-62 adds .fwork. Matching is by the entry's
// last suffix under ASCII case folding.
var pythonAbsenceSuffixes = map[string]bool{
	".py": true, ".pyc": true, ".so": true,
	".pyd": true, ".pyw": true, ".fwork": true,
}

// pythonAbsenceArchives are the last suffixes of the archive files a
// sys.path entry, PYTHONPATH or the interpreter's own argument can name.
// zipimport serves any name from one, whatever the archive's stem, so any
// such non-directory entry refuses every name. An archive under another
// suffix is not covered.
var pythonAbsenceArchives = map[string]bool{
	".zip": true, ".egg": true, ".whl": true, ".pyz": true, ".pyzw": true,
}

// pythonAbsenceEntryScripts name the script the interpreter runs, which
// may be a tree file, so they are never proven outside.
var pythonAbsenceEntryScripts = map[string]bool{"__main__": true, "__mp_main__": true}

// pythonAbsenceInventory is the LX-62 whole-view inventory. It belongs to
// one ReadFile or ReadFiles call, like the TypeScript package inventory, and
// is built at most once per call.
type pythonAbsenceInventory struct {
	ready   bool
	refused bool
	stems   map[string]bool
}

// outside reports Outside(N): N is in E1 scope and no entry of the view can
// supply it to the path finder (E2 to E4). The claim covers view files only.
func (i *pythonAbsenceInventory) outside(ctx context.Context, repo repositoryFS, name string) bool {
	if i == nil || !pythonIdentifier(name) || pythonReservedDeclaration(name) || pythonAbsenceEntryScripts[name] {
		return false
	}
	if !i.ready {
		i.stems = make(map[string]bool)
		i.refused = !i.load(ctx, repo)
		i.ready = true
	}
	return !i.refused && !i.stems[strings.ToLower(name)]
}

// load walks the whole view under the inventory bounds. A symbolic link is
// never followed: it blocks its own stem only. load returns false when a
// global blocker applies: any .pth entry, archive file or link with an
// archive suffix (E3), a root __init__ with a suffix in L (the view is then a
// package importable under its directory's name, which the view does not
// carry), any non-ASCII stem (E2c), and any unlisted directory, unreadable
// entry, path the view cannot carry or reached limit (E4). It records each folded
// stem that blocks a name (E2a, E2b). The view root's own .git entry is VCS
// metadata, not walked and not a search root.
func (i *pythonAbsenceInventory) load(ctx context.Context, repo repositoryFS) bool {
	const maxInventoryEntries = 32 * maxPackageEntries
	dirs := []string{"."}
	seen := 0
	for len(dirs) != 0 {
		if ctx.Err() != nil {
			return false
		}
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		entries, code := packageEntries(repo, dir)
		if code != "" {
			return false
		}
		seen += len(entries)
		if seen > maxInventoryEntries {
			return false
		}
		for _, entry := range entries {
			name := entry.Name()
			if dir == "." && name == ".git" && (entry.IsDir() || entry.Type().IsRegular()) {
				continue
			}
			full := path.Join(dir, name)
			stem, _, _ := strings.Cut(name, ".")
			suffix := strings.ToLower(path.Ext(name))
			if !validTreePath(full) || strings.EqualFold(name, ".git") || !pythonASCII(stem) || suffix == ".pth" {
				return false
			}
			link := entry.Type()&fs.ModeSymlink != 0
			if !link {
				info, err := entry.Info()
				if err != nil {
					return false
				}
				link = info.Mode()&fs.ModeSymlink != 0
			}
			rootInit := dir == "." && strings.EqualFold(stem, "__init__") && pythonAbsenceSuffixes[suffix]
			if link {
				if pythonAbsenceArchives[suffix] || rootInit {
					return false
				}
			} else if entry.IsDir() {
				dirs = append(dirs, full)
			} else if pythonAbsenceArchives[suffix] || rootInit {
				return false
			} else if !pythonAbsenceSuffixes[suffix] {
				continue
			}
			i.stems[strings.ToLower(stem)] = true
		}
	}
	return true
}
