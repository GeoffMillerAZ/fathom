// Package gittree is provisional: a read-only fs.FS over one tree of a git
// repository, read from its object store with the standard library only.
//
// It runs no git binary and makes no network call. Every object is hashed and
// compared with its id before a byte of it is used. It reads SHA-1
// repositories with loose objects and version 2 pack indexes. It does not read
// alternates, replace refs or a reftable, and an object it cannot find is an
// error, never an empty file.
//
// A symlink is read with ReadLink and never followed. A submodule is listed as
// irregular: its content is in another repository and is not read. Neither
// opens as a file.
package gittree

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrCorrupt is an object, pack or index whose bytes are not what it says.
	ErrCorrupt = errors.New("corrupt git data")
	// ErrLimit is a repository past one of the Limits.
	ErrLimit = errors.New("git read limit exceeded")
	// ErrNotFound is a revision or object the repository does not hold.
	ErrNotFound = errors.New("not found in the repository")
	// ErrUnsupported is a repository or entry this package does not read.
	ErrUnsupported = errors.New("not supported")
)

// Limits bound what one Tree reads. Zero takes the default.
type Limits struct {
	MaxObjectBytes int64 // one object or delta, default 64 MiB
	MaxDeltaDepth  int   // deltas applied to rebuild one object, default 4095
	MaxEntries     int   // files and directories of the tree, default 200000
	MaxCommits     int   // commits of one ListFirstParents range or one ~N, default 100000
}

func (l Limits) withDefaults() (Limits, error) {
	if l.MaxObjectBytes < 0 || l.MaxDeltaDepth < 0 || l.MaxEntries < 0 || l.MaxCommits < 0 {
		return l, errors.New("a git read limit is negative")
	}
	if l.MaxObjectBytes == 0 {
		l.MaxObjectBytes = 64 << 20
	}
	if l.MaxDeltaDepth == 0 {
		l.MaxDeltaDepth = 4095
	}
	if l.MaxEntries == 0 {
		l.MaxEntries = 200000
	}
	if l.MaxCommits == 0 {
		l.MaxCommits = 100000
	}
	return l, nil
}

// Git tree entry modes.
const (
	modeDir        = 0o040000
	modeExecutable = 0o100755
	modeSymlink    = 0o120000
	modeGitlink    = 0o160000
)

type node struct {
	mode     uint32
	id       oid
	children []string // base names of a directory, sorted
}

// Tree is one verified git tree. It is safe for concurrent reads.
type Tree struct {
	store *store
	id    oid
	nodes map[string]*node // by fs path, "." is the root
}

var (
	_ fs.ReadDirFS  = (*Tree)(nil)
	_ fs.ReadFileFS = (*Tree)(nil)
	_ fs.ReadLinkFS = (*Tree)(nil)
)

// OpenGitTree opens the tree of rev in the repository at dir: a checkout, a
// linked worktree, a bare repository or a .git directory. rev is HEAD, a ref
// name or a full object id of a commit, tag or tree, or a short id of seven
// or more digits that one object has. A commit may be followed by ~N, its
// Nth first parent. Every tree below it is read and verified now. A blob is read and verified when it is opened.
func OpenGitTree(dir, rev string, limits Limits) (*Tree, error) {
	limits, err := limits.withDefaults()
	if err != nil {
		return nil, err
	}
	s, err := openStore(dir, limits)
	if err != nil {
		return nil, withoutHostPath(err)
	}
	t, err := s.openTree(rev)
	return t, withoutHostPath(err)
}

func (s *store) openTree(rev string) (*Tree, error) {
	id, content, err := s.treeOf(rev)
	if err != nil {
		return nil, err
	}
	t := &Tree{store: s, id: id, nodes: map[string]*node{".": {mode: modeDir, id: id}}}
	if err := t.load(".", content, 0); err != nil {
		return nil, err
	}
	return t, nil
}

// hostError is a file system error with the repository's location removed. It
// matches what its cause matches and does not unwrap to it.
type hostError struct {
	text  string
	cause error
}

func (e *hostError) Error() string        { return e.text }
func (e *hostError) Is(target error) bool { return errors.Is(e.cause, target) }

// withoutHostPath keeps only the file name of a path an error carries.
func withoutHostPath(err error) error {
	var pe *fs.PathError
	if !errors.As(err, &pe) {
		return err
	}
	return &hostError{strings.ReplaceAll(err.Error(), pe.Path, filepath.Base(pe.Path)), err}
}

// TreeID is the git id of the tree, which its bytes were verified against.
func (t *Tree) TreeID() string { return t.id.String() }

// maxNesting bounds the directory depth of a tree.
const maxNesting = 1000

// load adds the entries of one tree object under dir.
func (t *Tree) load(dir string, content []byte, depth int) error {
	parent := t.nodes[dir]
	bad := func(what string) error {
		return fmt.Errorf("tree %s: %s: %w", parent.id, what, ErrCorrupt)
	}
	if depth > maxNesting {
		return fmt.Errorf("tree nesting over %d: %w", maxNesting, ErrLimit)
	}
	for len(content) > 0 {
		head, rest, ok := bytes.Cut(content, []byte{0})
		if !ok || len(rest) < len(oid{}) {
			return bad("truncated entry")
		}
		modeText, name, ok := strings.Cut(string(head), " ")
		mode, err := strconv.ParseUint(modeText, 8, 32)
		if !ok || err != nil {
			return bad("malformed entry")
		}
		if name == "" || name == "." || name == ".." || name == ".git" || strings.Contains(name, "/") {
			return bad("entry name that is not a file name")
		}
		child := &node{mode: uint32(mode)}
		copy(child.id[:], rest)
		content = rest[len(child.id):]
		full := path.Join(dir, name)
		if _, dup := t.nodes[full]; dup {
			return bad("one name twice")
		}
		if len(t.nodes) > t.store.limits.MaxEntries {
			return fmt.Errorf("more than %d entries: %w", t.store.limits.MaxEntries, ErrLimit)
		}
		t.nodes[full] = child
		parent.children = append(parent.children, name)
		if child.mode == modeDir {
			sub, err := t.store.readKind(child.id, "tree")
			if err != nil {
				return err
			}
			if err := t.load(full, sub, depth+1); err != nil {
				return err
			}
		}
	}
	slices.Sort(parent.children)
	return nil
}

func (t *Tree) node(op, name string) (*node, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	n, ok := t.nodes[name]
	if !ok {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return n, nil
}

func (n *node) fileMode() fs.FileMode {
	switch {
	case n.mode == modeDir:
		return fs.ModeDir | 0o755
	case n.mode == modeSymlink:
		return fs.ModeSymlink | 0o777
	case n.mode == modeExecutable:
		return 0o755
	case n.mode&0o170000 == 0o100000:
		return 0o644
	default: // a submodule, or a mode git does not write
		return fs.ModeIrregular
	}
}

// Open opens a directory or a regular file. A symlink is not followed.
func (t *Tree) Open(name string) (fs.File, error) {
	n, err := t.node("open", name)
	if err != nil {
		return nil, err
	}
	if n.mode == modeDir {
		entries, err := t.ReadDir(name)
		if err != nil {
			return nil, err
		}
		return &directory{info: t.info(name, n), entries: entries}, nil
	}
	content, err := t.ReadFile(name)
	if err != nil {
		return nil, err
	}
	i := t.info(name, n)
	i.size, i.sized = int64(len(content)), true
	return &file{Reader: bytes.NewReader(content), info: i}, nil
}

// ReadFile returns the verified bytes of a regular file.
func (t *Tree) ReadFile(name string) ([]byte, error) {
	n, err := t.node("read", name)
	if err != nil {
		return nil, err
	}
	if !n.fileMode().IsRegular() {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fmt.Errorf("not a regular file: %w", ErrUnsupported)}
	}
	content, err := t.store.readKind(n.id, "blob")
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: withoutHostPath(err)}
	}
	return content, nil
}

// ReadLink returns the verified target text of a symlink.
func (t *Tree) ReadLink(name string) (string, error) {
	n, err := t.node("readlink", name)
	if err != nil {
		return "", err
	}
	if n.mode != modeSymlink {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
	}
	content, err := t.store.readKind(n.id, "blob")
	if err != nil {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: withoutHostPath(err)}
	}
	return string(content), nil
}

// Lstat describes the entry at name, never through a symlink. It fails when
// the size of a blob cannot be read.
func (t *Tree) Lstat(name string) (fs.FileInfo, error) {
	n, err := t.node("lstat", name)
	if err != nil {
		return nil, err
	}
	i := t.info(name, n)
	if err := i.readSize(); err != nil {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: withoutHostPath(err)}
	}
	return i, nil
}

// ReadDir lists a directory in name order.
func (t *Tree) ReadDir(name string) ([]fs.DirEntry, error) {
	n, err := t.node("readdir", name)
	if err != nil {
		return nil, err
	}
	if n.mode != modeDir {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	entries := make([]fs.DirEntry, len(n.children))
	for i, child := range n.children {
		full := path.Join(name, child)
		entries[i] = entry{tree: t, name: full}
	}
	return entries, nil
}

func (t *Tree) info(name string, n *node) *info {
	return &info{tree: t, node: n, name: path.Base(name)}
}

type info struct {
	tree  *Tree
	node  *node
	name  string
	size  int64
	sized bool
}

func (i *info) readSize() error {
	if i.sized || i.node.mode == modeDir || i.node.fileMode()&fs.ModeIrregular != 0 {
		return nil
	}
	size, err := i.tree.store.size(i.node.id)
	if err != nil {
		return err
	}
	i.size, i.sized = size, true
	return nil
}

func (i *info) Name() string       { return i.name }
func (i *info) Size() int64        { return i.size }
func (i *info) Mode() fs.FileMode  { return i.node.fileMode() }
func (i *info) ModTime() time.Time { return time.Time{} }
func (i *info) IsDir() bool        { return i.node.mode == modeDir }
func (i *info) Sys() any           { return nil }

type entry struct {
	tree *Tree
	name string
}

func (e entry) Name() string               { return path.Base(e.name) }
func (e entry) Type() fs.FileMode          { return e.tree.nodes[e.name].fileMode().Type() }
func (e entry) IsDir() bool                { return e.Type().IsDir() }
func (e entry) Info() (fs.FileInfo, error) { return e.tree.Lstat(e.name) }

type file struct {
	*bytes.Reader
	info *info
}

func (f *file) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *file) Close() error               { return nil }

type directory struct {
	info    *info
	entries []fs.DirEntry
}

func (d *directory) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *directory) Close() error               { return nil }
func (d *directory) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.name, Err: errors.New("is a directory")}
}

func (d *directory) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		all := d.entries
		d.entries = nil
		return all, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(d.entries))
	some := d.entries[:n]
	d.entries = d.entries[n:]
	return some, nil
}
