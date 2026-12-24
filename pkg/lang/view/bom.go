package view

import (
	"bufio"
	"bytes"
	"io/fs"
	"path"
)

// WithoutByteOrderMark returns the bytes of the file at name without a leading UTF-8 byte order mark, so the
// mark changes no answer. Line numbers do not move. The Go tool refuses the mark in go.mod and go.work, so those
// keep it.
//
// Provisional: see the package comment.
func WithoutByteOrderMark(name string, src []byte) []byte {
	if base := path.Base(name); base == "go.mod" || base == "go.work" {
		return src
	}
	return withoutByteOrderMark(src)
}

// WithoutByteOrderMarks is fsys with each file read as WithoutByteOrderMark returns it, for a reader that opens
// the files itself.
//
// Provisional: see the package comment.
func WithoutByteOrderMarks(fsys fs.FS) fs.FS { return markless{fsys} }

type markless struct{ fsys fs.FS }

func (m markless) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(m.fsys, name) }
func (m markless) Stat(name string) (fs.FileInfo, error)      { return fs.Stat(m.fsys, name) }
func (m markless) Lstat(name string) (fs.FileInfo, error)     { return fs.Lstat(m.fsys, name) }
func (m markless) ReadLink(name string) (string, error)       { return fs.ReadLink(m.fsys, name) }

// Open leaves a directory and anything that is not a regular file as it is. Stat keeps the size on disk.
func (m markless) Open(name string) (fs.File, error) {
	f, err := m.fsys.Open(name)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return f, nil
	}
	br := bufio.NewReader(f)
	// A file shorter than the mark, or one that does not read, is left to the caller's read.
	if head, _ := br.Peek(3); len(head) == 3 && len(WithoutByteOrderMark(name, head)) == 0 {
		_, _ = br.Discard(3)
	}
	return marklessFile{f, br}, nil
}

type marklessFile struct {
	fs.File
	r *bufio.Reader
}

func (f marklessFile) Read(p []byte) (int, error) { return f.r.Read(p) }

func withoutByteOrderMark(src []byte) []byte {
	return bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
}
