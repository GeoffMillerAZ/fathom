package lang

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"slices"
	"strings"
)

// treeDigestVersion opens the digest input. A change to the framing or to
// the mode names changes it, so an old digest never matches a new rule.
const treeDigestVersion = "fathom-lang tree digest v1\n"

// Tree digest mode names. A regular file is executable when its mode has the
// owner execute bit, the rule the file-level tree delta applies.
const (
	treeModeRegular    = "regular"
	treeModeExecutable = "executable"
	treeModeSymlink    = "symlink"
)

// DigestTree names a tree by one SHA-256 over its regular files and symlinks,
// provisional. Each entry is framed as a length-prefixed slash path, a
// length-prefixed mode and the SHA-256 of its content. A symlink's content is
// its target text, read through fs.ReadLink and never followed. Entries sort
// by slash path, so the order a file system lists them in changes nothing,
// and the digest is returned in hex.
//
// The mode comes only from fs.FileMode bits. A file system that reports no
// mode bits reads as regular. os.DirFS and a zip file system of the same files
// agree. embed.FS reports every file as 0444, so it reads an executable file
// as regular and agrees with the others only for a tree with no executable
// file. Directories carry no entry, so an empty directory does not change the
// digest. Any other kind of entry, or a symlink the file system
// cannot read, is an error: a digest that skips part of the tree would name a
// snapshot that does not exist.
func DigestTree(fsys fs.FS) (string, error) {
	entries, err := treeEntries(fsys)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte(treeDigestVersion))
	for _, e := range entries {
		writeTreeFrame(h, []byte(e.path))
		writeTreeFrame(h, []byte(e.mode))
		writeTreeFrame(h, e.sum[:])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// treeEntry is one digested path: its slash path, its mode name and the
// SHA-256 of its content.
type treeEntry struct {
	path string
	mode string
	sum  [sha256.Size]byte
}

// treeEntries lists the digested entries of fsys sorted by slash path.
func treeEntries(fsys fs.FS) ([]treeEntry, error) {
	var entries []treeEntry
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry, err := hashTreeEntry(fsys, name, info)
		if err != nil {
			return err
		}
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b treeEntry) int { return strings.Compare(a.path, b.path) })
	return entries, nil
}

// hashTreeEntry reads one non-directory entry as its mode and content digest.
func hashTreeEntry(fsys fs.FS, name string, info fs.FileInfo) (treeEntry, error) {
	entry := treeEntry{path: name}
	switch info.Mode().Type() {
	case 0:
		entry.mode = treeModeRegular
		if info.Mode().Perm()&0o100 != 0 {
			entry.mode = treeModeExecutable
		}
		file, err := fsys.Open(name)
		if err != nil {
			return entry, err
		}
		defer file.Close()
		h := sha256.New()
		if _, err := io.Copy(h, file); err != nil {
			return entry, err
		}
		copy(entry.sum[:], h.Sum(nil))
	case fs.ModeSymlink:
		target, err := fs.ReadLink(fsys, name)
		if err != nil {
			return entry, err
		}
		entry.mode = treeModeSymlink
		entry.sum = sha256.Sum256([]byte(target))
	default:
		return entry, fmt.Errorf("%s: not a regular file or symlink", name)
	}
	return entry, nil
}

// writeTreeFrame writes b behind its length as a big-endian uint64.
func writeTreeFrame(h hash.Hash, b []byte) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(b)))
	h.Write(n[:])
	h.Write(b)
}
