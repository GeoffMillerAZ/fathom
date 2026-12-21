package needrecord

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
)

const (
	maxEntries = 1000000
	maxFile    = 512 << 20
	maxTotal   = 16 << 30
)

type EntryInfo struct {
	Path string
	Kind byte
	Mode fs.FileMode
	Link string
}
type Visitor func(EntryInfo, io.Reader) error
type fileEntry struct {
	EntryInfo
	size int64
}

// Digest walks the root's admitted projection, optionally streaming the same
// exact input to a caller-controlled visitor. It opens no symlink targets.
func Digest(ctx context.Context, root fs.FS, visit Visitor) (string, error) {
	entries := make([]fileEntry, 0)
	var total int64
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return Fail(BindingLimit, err.Error())
		}
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		switch path.Base(name) {
		case ".git", ".hg", ".svn", ".bzr":
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if len(entries) >= maxEntries {
			return Fail(BindingLimit, "package record input entry limit")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		e := fileEntry{EntryInfo: EntryInfo{Path: name, Mode: info.Mode().Perm()}, size: info.Size()}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			e.Kind = 'l'
			e.Mode = 0
			e.Link, err = fs.ReadLink(root, name)
			if err != nil {
				return err
			}
			e.size = int64(len(e.Link))
		case info.IsDir():
			e.Kind = 'd'
			e.size = 0
		case info.Mode().IsRegular():
			e.Kind = 'f'
		default:
			return fmt.Errorf("irregular package record input %q", name)
		}
		if e.size > maxFile || e.size < 0 || total > maxTotal-e.size {
			return Fail(BindingLimit, "package record input byte limit")
		}
		total += e.size
		entries = append(entries, e)
		return nil
	})
	if err != nil {
		return "", err
	}
	slices.SortFunc(entries, func(a, b fileEntry) int {
		if a.Path < b.Path {
			return -1
		}
		if a.Path > b.Path {
			return 1
		}
		return 0
	})
	h := sha256.New()
	_, _ = io.WriteString(h, "fathom-needs-root-v1\x00")
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return "", Fail(BindingLimit, err.Error())
		}
		_, _ = h.Write([]byte{e.Kind})
		var framed [8]byte
		binary.BigEndian.PutUint32(framed[:4], uint32(len(e.Path)))
		_, _ = h.Write(framed[:4])
		_, _ = io.WriteString(h, e.Path)
		binary.BigEndian.PutUint32(framed[:4], uint32(e.Mode))
		_, _ = h.Write(framed[:4])
		binary.BigEndian.PutUint64(framed[:], uint64(e.size))
		_, _ = h.Write(framed[:])
		if e.Kind == 'l' {
			_, _ = io.WriteString(h, e.Link)
		}
		if e.Kind != 'f' {
			if visit != nil {
				if err := visit(e.EntryInfo, nil); err != nil {
					return "", err
				}
			}
			continue
		}
		f, err := root.Open(e.Path)
		if err != nil {
			return "", err
		}
		info, err := f.Stat()
		if err == nil && (!info.Mode().IsRegular() || info.Size() != e.size || info.Mode().Perm() != e.Mode) {
			err = fmt.Errorf("package record input changed: %s", e.Path)
		}
		if err == nil {
			lr := &io.LimitedReader{R: contextReader{ctx, f}, N: e.size + 1}
			reader := io.TeeReader(lr, h)
			if visit != nil {
				err = visit(e.EntryInfo, reader)
			} else {
				_, err = io.Copy(io.Discard, reader)
			}
			if err == nil && lr.N != 1 {
				err = fmt.Errorf("package record input changed: %s", e.Path)
			}
		}
		closeErr := f.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(b []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, Fail(BindingLimit, e.Error())
	}
	return c.r.Read(b)
}
