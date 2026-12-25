package compose

import (
	"bytes"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
)

// goMemFS is a tree of the named files and their folders, held in memory. The
// deps reader reads it where only the given paths are to exist.
type goMemFS map[string][]byte

type goMemInfo struct {
	name string
	size int64
	dir  bool
}

func (i goMemInfo) Name() string       { return i.name }
func (i goMemInfo) Size() int64        { return i.size }
func (i goMemInfo) ModTime() time.Time { return time.Time{} }
func (i goMemInfo) IsDir() bool        { return i.dir }
func (i goMemInfo) Sys() any           { return nil }
func (i goMemInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o500
	}
	return 0o400
}

type goMemFile struct {
	info    goMemInfo
	data    *bytes.Reader
	entries []fs.DirEntry
}

func (f *goMemFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *goMemFile) Read(b []byte) (int, error) { return f.data.Read(b) }
func (f *goMemFile) Close() error               { return nil }

func (f *goMemFile) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		n = len(f.entries)
	} else if len(f.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(f.entries))
	out := f.entries[:n]
	f.entries = f.entries[n:]
	return out, nil
}

func (m goMemFS) Lstat(name string) (fs.FileInfo, error) {
	if data, ok := m[name]; ok {
		return goMemInfo{name: path.Base(name), size: int64(len(data))}, nil
	}
	for file := range m {
		if name == "." || strings.HasPrefix(file, name+"/") {
			return goMemInfo{name: path.Base(name), dir: true}, nil
		}
	}
	return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
}

func (m goMemFS) Open(name string) (fs.File, error) {
	info, err := m.Lstat(name)
	if err != nil {
		return nil, err
	}
	f := &goMemFile{info: info.(goMemInfo), data: bytes.NewReader(m[name])}
	if !f.info.dir {
		return f, nil
	}
	children := map[string]bool{}
	for file := range m {
		rest, ok := file, true
		if name != "." {
			rest, ok = strings.CutPrefix(file, name+"/")
		}
		if ok {
			child, _, _ := strings.Cut(rest, "/")
			children[child] = true
		}
	}
	for _, child := range slices.Sorted(maps.Keys(children)) {
		at, err := m.Lstat(path.Join(name, child))
		if err != nil {
			return nil, err
		}
		f.entries = append(f.entries, fs.FileInfoToDirEntry(at))
	}
	return f, nil
}
