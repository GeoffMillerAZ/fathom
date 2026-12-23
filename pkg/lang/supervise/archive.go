package supervise

// A tarball as a read-only file system, held in memory (provisional). The input is hostile: nothing is
// extracted to disk, and anything but a regular file or a directory under a clean relative name refuses the
// whole archive.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// ArchiveLimits caps one tree. A zero field is its default.
type ArchiveLimits struct {
	// Bytes is the most file content one tree may hold, 1 GiB by default.
	Bytes int64
	// Entries is the most entries the tarball may hold, and the most files and directories its tree may hold,
	// parents it only implies among them. 200000 by default.
	Entries int
}

// ArchiveError is why OpenArchive refused a tarball. Reason is one of absolute-name, unsafe-name, link,
// special-file, duplicate-name, name-too-long, too-large, too-many-entries or malformed.
type ArchiveError struct {
	Reason string
	Entry  int // the 1-based position of the entry in the tarball
}

func (e *ArchiveError) Error() string {
	return fmt.Sprintf("supervise: archive refused: %s at entry %d", e.Reason, e.Entry)
}

// maxNameBytes bounds an entry's name, and so its depth.
const maxNameBytes = 4096

// endMarkerBytes is the two zero blocks that end a tar stream.
const endMarkerBytes = 1024

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Archive is a tarball's tree as an fs.FS.
type Archive struct {
	nodes map[string]*node // every file and directory by slash path, "." the root
	files []string         // the regular files, sorted
	size  int64
}

type node struct {
	name     string
	mode     fs.FileMode
	data     []byte
	children []string // names, of a directory
	listed   bool     // the tarball named it
}

// OpenArchive reads a tar stream, gzipped or not, into memory.
func OpenArchive(r io.Reader, limits ArchiveLimits) (*Archive, error) {
	if limits.Bytes <= 0 {
		limits.Bytes = 1 << 30
	}
	if limits.Entries <= 0 {
		limits.Entries = 200000
	}
	br := bufio.NewReader(r)
	var src io.Reader = br
	var zipped *gzip.Reader
	if magic, _ := br.Peek(2); bytes.Equal(magic, []byte{0x1f, 0x8b}) {
		z, err := gzip.NewReader(br)
		if err != nil {
			return nil, &ArchiveError{Reason: "malformed"}
		}
		zipped, src = z, z
	}
	a := &Archive{nodes: map[string]*node{".": {name: ".", mode: fs.ModeDir | 0o755}}}
	counted := &countingReader{r: src}
	tr := tar.NewReader(counted)
	for i := 1; ; i++ {
		before := counted.n
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			// archive/tar ends the same way on a stream cut between members. Each file was read whole, so this call
			// read under a block of padding and then the marker, unless the marker is not there.
			if counted.n-before < endMarkerBytes {
				return nil, &ArchiveError{Reason: "malformed", Entry: i}
			}
			break
		}
		refuse := func(reason string) (*Archive, error) { return nil, &ArchiveError{Reason: reason, Entry: i} }
		// ErrInsecurePath comes with a header. The name checks below decide it.
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return refuse("malformed")
		}
		if i > limits.Entries {
			return refuse("too-many-entries")
		}
		switch h.Typeflag {
		case tar.TypeXGlobalHeader:
			continue
		case tar.TypeSymlink, tar.TypeLink:
			return refuse("link")
		case tar.TypeReg, tar.TypeDir:
		default:
			return refuse("special-file")
		}
		if len(h.Name) > maxNameBytes {
			return refuse("name-too-long")
		}
		if strings.HasPrefix(h.Name, "/") {
			return refuse("absolute-name")
		}
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag == tar.TypeDir {
			name = strings.TrimSuffix(name, "/")
			if name == "" || name == "." {
				continue
			}
		}
		if name == "." || !fs.ValidPath(name) {
			return refuse("unsafe-name")
		}
		n := &node{name: path.Base(name), mode: fs.ModeDir | 0o755, listed: true}
		if h.Typeflag == tar.TypeReg {
			if h.Size > limits.Bytes-a.size {
				return refuse("too-large")
			}
			n.mode = fs.FileMode(h.Mode) & fs.ModePerm
			if n.data, err = io.ReadAll(tr); err != nil {
				return refuse("malformed")
			}
			a.size += int64(len(n.data))
			a.files = append(a.files, name)
		}
		if !a.add(name, n) {
			return refuse("duplicate-name")
		}
		if len(a.nodes)-1 > limits.Entries { // the root is not counted
			return refuse("too-many-entries")
		}
	}
	if zipped != nil {
		// The checksum is at the end of the stream, past the tar's end marker.
		if rest, err := io.Copy(io.Discard, io.LimitReader(zipped, 1<<20)); err != nil || rest == 1<<20 {
			return nil, &ArchiveError{Reason: "malformed"}
		}
	}
	slices.Sort(a.files)
	for _, n := range a.nodes {
		slices.Sort(n.children)
	}
	return a, nil
}

// add puts n at name, making its parents. It is false when the name is taken or a parent is a file.
func (a *Archive) add(name string, n *node) bool {
	if old := a.nodes[name]; old != nil {
		if old.listed || !old.mode.IsDir() || !n.mode.IsDir() {
			return false
		}
		old.listed = true
		return true
	}
	a.nodes[name] = n
	for child := name; ; {
		dir := path.Dir(child)
		parent := a.nodes[dir]
		if parent != nil {
			if !parent.mode.IsDir() {
				return false
			}
			parent.children = append(parent.children, path.Base(child))
			return true
		}
		a.nodes[dir] = &node{name: path.Base(dir), mode: fs.ModeDir | 0o755, children: []string{path.Base(child)}}
		child = dir
	}
}

func (a *Archive) find(op, name string) (*node, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	n := a.nodes[name]
	if n == nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return n, nil
}

// Open opens a file or a directory of the tree.
func (a *Archive) Open(name string) (fs.File, error) {
	n, err := a.find("open", name)
	if err != nil {
		return nil, err
	}
	if !n.mode.IsDir() {
		return &archiveFile{Reader: bytes.NewReader(n.data), node: n}, nil
	}
	entries, err := a.ReadDir(name)
	return &archiveDir{node: n, entries: entries}, err
}

// ReadDir lists a directory sorted by name.
func (a *Archive) ReadDir(name string) ([]fs.DirEntry, error) {
	n, err := a.find("readdir", name)
	if err != nil {
		return nil, err
	}
	if !n.mode.IsDir() {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	entries := make([]fs.DirEntry, len(n.children))
	for i, c := range n.children {
		entries[i] = fs.FileInfoToDirEntry(a.nodes[path.Join(name, c)])
	}
	return entries, nil
}

func (n *node) Name() string       { return n.name }
func (n *node) Size() int64        { return int64(len(n.data)) }
func (n *node) Mode() fs.FileMode  { return n.mode }
func (n *node) ModTime() time.Time { return time.Time{} }
func (n *node) IsDir() bool        { return n.mode.IsDir() }
func (n *node) Sys() any           { return nil }

type archiveFile struct {
	*bytes.Reader
	node *node
}

func (f *archiveFile) Stat() (fs.FileInfo, error) { return f.node, nil }
func (f *archiveFile) Close() error               { return nil }

type archiveDir struct {
	node    *node
	entries []fs.DirEntry
}

func (d *archiveDir) Stat() (fs.FileInfo, error) { return d.node, nil }
func (d *archiveDir) Close() error               { return nil }
func (d *archiveDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.node.name, Err: errors.New("is a directory")}
}

func (d *archiveDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		all := d.entries
		d.entries = nil
		return all, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(d.entries))
	part := d.entries[:n]
	d.entries = d.entries[n:]
	return part, nil
}
