package view

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// patchFS is base with a patch over it. files are the paths the patch wrote,
// gone the base paths it removed and dirs the directories that hold a file it
// wrote.
type patchFS struct {
	base  fs.FS
	files map[string]patchFile
	gone  map[string]bool
	dirs  map[string]bool
}

// PatchBytes counts the resulting file contents retained by this patch
// alone. A small hunk can retain a much larger file. The base is shared.
func (p *patchFS) PatchBytes() int {
	total := 0
	for _, f := range p.files {
		total += len(f.data)
	}
	return total
}

type patchFile struct {
	data []byte
	mode string
}

type patchInfo struct {
	name string
	size int64
	mode fs.FileMode
}

func (i patchInfo) Name() string               { return i.name }
func (i patchInfo) Size() int64                { return i.size }
func (i patchInfo) Mode() fs.FileMode          { return i.mode }
func (i patchInfo) ModTime() time.Time         { return time.Time{} }
func (i patchInfo) IsDir() bool                { return i.mode.IsDir() }
func (i patchInfo) Sys() any                   { return nil }
func (i patchInfo) Type() fs.FileMode          { return i.mode.Type() }
func (i patchInfo) Info() (fs.FileInfo, error) { return i, nil }

func (f patchFile) info(name string) patchInfo {
	mode := fs.FileMode(0o644)
	switch f.mode {
	case "100755":
		mode = 0o755
	case "120000":
		mode = fs.ModeSymlink | 0o777
	}
	return patchInfo{name: path.Base(name), size: int64(len(f.data)), mode: mode}
}

// Lstat is the entry at name, never through a symlink.
func (p *patchFS) Lstat(name string) (fs.FileInfo, error) {
	missing := &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrInvalid}
	}
	if f, ok := p.files[name]; ok {
		return f.info(name), nil
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if _, ok := p.files[dir]; ok {
			return nil, missing
		}
		// A removed entry has nothing of base below it. It may have been a
		// symlink, so base must not be read through it.
		if p.gone[dir] {
			if p.dirs[name] {
				return patchInfo{name: path.Base(name), mode: fs.ModeDir | 0o755}, nil
			}
			return nil, missing
		}
	}
	info, err := fs.Lstat(p.base, name)
	if p.dirs[name] && name != "." {
		if err == nil && info.IsDir() {
			return info, nil
		}
		return patchInfo{name: path.Base(name), mode: fs.ModeDir | 0o755}, nil
	}
	if p.gone[name] {
		return nil, missing
	}
	return info, err
}

// ReadLink is the target text of the symlink at name.
func (p *patchFS) ReadLink(name string) (string, error) {
	info, err := p.Lstat(name)
	if err != nil {
		return "", err
	}
	if info.Mode().Type() != fs.ModeSymlink {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
	}
	if f, ok := p.files[name]; ok {
		return string(f.data), nil
	}
	return fs.ReadLink(p.base, name)
}

// resolve follows every symlink of name inside the tree, so a link base
// holds reads the patched file it points at.
func (p *patchFS) resolve(name string) (string, fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return "", nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	done, rest, hops := ".", strings.Split(name, "/"), 0
	info, err := p.Lstat(done)
	for err == nil && len(rest) > 0 {
		next := path.Join(done, rest[0])
		rest = rest[1:]
		if info, err = p.Lstat(next); err != nil || info.Mode().Type() != fs.ModeSymlink {
			done = next
			continue
		}
		target, linkErr := p.ReadLink(next)
		joined := path.Join(done, target)
		if hops++; linkErr != nil || hops > 40 || path.IsAbs(target) || !fs.ValidPath(joined) {
			return "", nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
		}
		if joined != "." {
			rest = append(strings.Split(joined, "/"), rest...)
		}
		done = "."
		info, err = p.Lstat(done)
	}
	return done, info, err
}

// Stat is the entry name leads to.
func (p *patchFS) Stat(name string) (fs.FileInfo, error) {
	at, info, err := p.resolve(name)
	if err != nil || at == name {
		return info, err
	}
	return patchInfo{name: path.Base(name), size: info.Size(), mode: info.Mode()}, nil
}

// ReadDir lists a directory of the patched tree, sorted by name.
func (p *patchFS) ReadDir(name string) ([]fs.DirEntry, error) {
	at, info, err := p.resolve(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	var out []fs.DirEntry
	seen := map[string]bool{}
	if base, err := fs.Lstat(p.base, at); err == nil && base.IsDir() {
		entries, err := fs.ReadDir(p.base, at)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			child := path.Join(at, e.Name())
			// A gone child that holds new files is listed below as a directory.
			if _, written := p.files[child]; written || p.gone[child] {
				continue
			}
			seen[child] = true
			out = append(out, e)
		}
	}
	for child, f := range p.files {
		if path.Dir(child) == at {
			out = append(out, f.info(child))
		}
	}
	for child := range p.dirs {
		if child != "." && path.Dir(child) == at && !seen[child] {
			out = append(out, patchInfo{name: path.Base(child), mode: fs.ModeDir | 0o755})
		}
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out, nil
}

// Open reads a patched file from memory and any other from base.
func (p *patchFS) Open(name string) (fs.File, error) {
	at, info, err := p.resolve(name)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		entries, err := p.ReadDir(at)
		if err != nil {
			return nil, err
		}
		return &patchDir{info: patchInfo{name: path.Base(name), mode: info.Mode()}, entries: entries}, nil
	}
	if f, ok := p.files[at]; ok {
		return &patchOpen{info: f.info(name), Reader: bytes.NewReader(f.data)}, nil
	}
	return p.base.Open(at)
}

type patchOpen struct {
	info patchInfo
	*bytes.Reader
}

func (f *patchOpen) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *patchOpen) Close() error               { return nil }

type patchDir struct {
	info    patchInfo
	entries []fs.DirEntry
}

func (d *patchDir) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *patchDir) Close() error               { return nil }
func (d *patchDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.name, Err: fs.ErrInvalid}
}

func (d *patchDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := d.entries
		d.entries = nil
		return out, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(d.entries))
	out := d.entries[:n]
	d.entries = d.entries[n:]
	return out, nil
}
