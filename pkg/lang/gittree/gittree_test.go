package gittree

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

func recorded(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// listing prints a tree the way git ls-tree -r does.
func listing(t *testing.T, tree *Tree) string {
	t.Helper()
	var lines []string
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		e := tree.nodes[name]
		kind := "blob"
		if e.mode == modeGitlink {
			kind = "commit"
		}
		lines = append(lines, fmt.Sprintf("%06o %s %s\t%s\n", e.mode, kind, e.id, name))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(lines, func(i, j int) bool {
		return lines[i][strings.IndexByte(lines[i], '\t'):] < lines[j][strings.IndexByte(lines[j], '\t'):]
	})
	return strings.Join(lines, "")
}

// blobs prints a tree's files the way git cat-file --batch prints them.
func blobs(t *testing.T, tree *Tree) string {
	t.Helper()
	var out bytes.Buffer
	for _, line := range strings.SplitAfter(listing(t, tree), "\n") {
		head, name, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !ok || strings.HasPrefix(head, "160000") {
			continue
		}
		var content []byte
		if strings.HasPrefix(head, "120000") {
			target, err := tree.ReadLink(name)
			if err != nil {
				t.Fatal(err)
			}
			content = []byte(target)
		} else {
			b, err := fs.ReadFile(tree, name)
			if err != nil {
				t.Fatal(err)
			}
			content = b
		}
		info, err := tree.Lstat(name)
		if err != nil || info.Size() != int64(len(content)) {
			t.Fatalf("%s: size %v %v, want %d", name, info, err, len(content))
		}
		fmt.Fprintf(&out, "%s blob %d\n%s\n", strings.Fields(head)[2], len(content), content)
	}
	return out.String()
}

func TestGitTreeMatchesRecordedGitOutput(t *testing.T) {
	full := strings.TrimSpace(string(recorded(t, "full.tree-id")))
	plain := strings.TrimSpace(string(recorded(t, "plain.tree-id")))
	for _, c := range []struct{ repo, rev, listing string }{
		{"ofs.git", full, "full.ls-tree"},
		{"ref.git", full, "full.ls-tree"},
		{"ofs.git", plain, "plain.ls-tree"},
		{"ref.git", plain, "plain.ls-tree"},
		{"loose.git", plain, "plain.ls-tree"},
	} {
		tree, err := OpenGitTree(filepath.Join("testdata", c.repo), c.rev, Limits{})
		if err != nil {
			t.Fatalf("%s %s: %v", c.repo, c.listing, err)
		}
		if tree.TreeID() != c.rev {
			t.Errorf("%s: tree id %s, want %s", c.repo, tree.TreeID(), c.rev)
		}
		if got, want := listing(t, tree), string(recorded(t, c.listing)); got != want {
			t.Errorf("%s listing:\n%s\nwant:\n%s", c.repo, got, want)
		}
		if c.rev == full {
			if got, want := blobs(t, tree), string(recorded(t, "full.cat-file")); got != want {
				t.Errorf("%s blob bytes differ from git cat-file", c.repo)
			}
		}
	}
}

func TestGitTreeSymlinkAndSubmoduleAreNotFiles(t *testing.T) {
	tree, err := OpenGitTree("testdata/ofs.git", strings.TrimSpace(string(recorded(t, "full.tree-id"))), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]fs.FileMode{"link": fs.ModeSymlink, "sub": fs.ModeIrregular} {
		info, err := tree.Lstat(name)
		if err != nil || info.Mode().Type() != mode {
			t.Errorf("%s: %v %v", name, info, err)
		}
		if _, err := tree.Open(name); err == nil {
			t.Errorf("%s opened as a file", name)
		}
	}
	sub, err := fs.Sub(tree, "pkg")
	if err != nil {
		t.Fatal(err)
	}
	if err := fstest.TestFS(sub, "a.go", "deep/b.go", "deep/c.go"); err != nil {
		t.Error(err)
	}
}

// repo is a hand-written loose object store.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) repo {
	r := repo{t, t.TempDir()}
	r.write("HEAD", []byte("ref: refs/heads/main\n"))
	r.write("objects/.keep", nil)
	return r
}

func (r repo) write(name string, b []byte) {
	r.t.Helper()
	p := filepath.Join(r.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func objectID(kind string, content []byte) string {
	sum := sha1.Sum(append(fmt.Appendf(nil, "%s %d\x00", kind, len(content)), content...))
	return hex.EncodeToString(sum[:])
}

func deflate(b []byte) []byte {
	var out bytes.Buffer
	w := zlib.NewWriter(&out)
	w.Write(b)
	w.Close()
	return out.Bytes()
}

// put stores content under id, which a corruption test makes wrong.
func (r repo) put(id, kind string, content []byte) {
	r.write("objects/"+id[:2]+"/"+id[2:], deflate(append(fmt.Appendf(nil, "%s %d\x00", kind, len(content)), content...)))
}

func (r repo) object(kind string, content []byte) string {
	id := objectID(kind, content)
	r.put(id, kind, content)
	return id
}

func treeEntryBytes(mode, name, id string) []byte {
	raw, _ := hex.DecodeString(id)
	return append([]byte(mode+" "+name+"\x00"), raw...)
}

func TestGitTreeResolvesRevisions(t *testing.T) {
	r := newRepo(t)
	blob := r.object("blob", []byte("x\n"))
	tree := r.object("tree", treeEntryBytes("100644", "f", blob))
	commit := r.object("commit", []byte("tree "+tree+"\n\nm\n"))
	tag := r.object("tag", []byte("object "+commit+"\ntype commit\ntag v1\n\nm\n"))
	r.write("refs/heads/main", []byte(commit+"\n"))
	r.write("packed-refs", []byte("# pack-refs with: peeled\n"+tag+" refs/tags/v1\n^"+commit+"\n"))
	for _, rev := range []string{"HEAD", "main", "refs/heads/main", "v1", "refs/tags/v1", commit, commit[:8], "HEAD~0", tag, tree} {
		got, err := OpenGitTree(r.dir, rev, Limits{})
		if err != nil || got.TreeID() != tree {
			t.Errorf("%s: %v", rev, err)
		}
	}
	for _, rev := range []string{"", "nope", commit[:6], "HEAD~1", "../HEAD", blob} {
		if _, err := OpenGitTree(r.dir, rev, Limits{}); err == nil {
			t.Errorf("%q opened", rev)
		}
	}
	// A checkout holds the store under .git, and a linked worktree names it.
	work := t.TempDir()
	if err := os.CopyFS(filepath.Join(work, ".git"), os.DirFS(r.dir)); err != nil {
		t.Fatal(err)
	}
	if got, err := OpenGitTree(work, "HEAD", Limits{}); err != nil || got.TreeID() != tree {
		t.Errorf("checkout: %v", err)
	}
	linked := newRepo(t)
	linked.write("commondir", []byte(filepath.ToSlash(r.dir)+"\n"))
	pointer := repo{t, t.TempDir()}
	pointer.write(".git", []byte("gitdir: "+linked.dir+"\n"))
	if got, err := OpenGitTree(pointer.dir, "HEAD", Limits{}); err != nil || got.TreeID() != tree {
		t.Errorf("worktree: %v", err)
	}
}

func TestGitTreeRefusesCorruptObjects(t *testing.T) {
	r := newRepo(t)
	good := []byte("good\n")
	id := objectID("blob", good)
	tree := r.object("tree", treeEntryBytes("100644", "f", id))
	whole := deflate([]byte("blob 5\x00good\n"))
	for name, stored := range map[string][]byte{
		"wrong content":  deflate([]byte("blob 5\x00evil\n")),
		"truncated":      whole[:len(whole)-6],
		"short of size":  deflate([]byte("blob 9\x00good\n")),
		"past its size":  deflate([]byte("blob 2\x00good\n")),
		"no header":      deflate([]byte("good\n")),
		"not compressed": []byte("good\n"),
		"trailing bytes": append(bytes.Clone(whole), 'x'),
	} {
		r.write("objects/"+id[:2]+"/"+id[2:], stored)
		got, err := OpenGitTree(r.dir, tree, Limits{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b, err := fs.ReadFile(got, "f"); !errors.Is(err, ErrCorrupt) || len(b) != 0 {
			t.Errorf("%s: read %d bytes, %v", name, len(b), err)
		}
	}
	// A tree whose bytes do not hash to its id is refused at open.
	r.put(tree, "tree", treeEntryBytes("100755", "f", id))
	if _, err := OpenGitTree(r.dir, tree, Limits{}); !errors.Is(err, ErrCorrupt) {
		t.Errorf("tree with wrong bytes: %v", err)
	}
	for name, content := range map[string][]byte{
		"dot dot":  treeEntryBytes("100644", "..", id),
		"slash":    treeEntryBytes("100644", "a/b", id),
		"dot git":  treeEntryBytes("100644", ".git", id),
		"twice":    append(treeEntryBytes("100644", "f", id), treeEntryBytes("100644", "f", id)...),
		"cut id":   treeEntryBytes("100644", "f", id)[:12],
		"bad mode": treeEntryBytes("10x644", "f", id),
	} {
		if _, err := OpenGitTree(r.dir, r.object("tree", content), Limits{}); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
	missing := r.object("tree", treeEntryBytes("40000", "d", objectID("tree", []byte("absent"))))
	if _, err := OpenGitTree(r.dir, missing, Limits{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing subtree: %v", err)
	}
}

func TestGitTreeRefusesDamagedPacks(t *testing.T) {
	full := strings.TrimSpace(string(recorded(t, "full.tree-id")))
	for _, name := range []string{"ofs.git", "ref.git"} {
		for _, ext := range []string{".pack", ".idx"} {
			for _, cut := range []bool{true, false} {
				dir := t.TempDir()
				if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", name))); err != nil {
					t.Fatal(err)
				}
				found, _ := filepath.Glob(filepath.Join(dir, "objects", "pack", "*"+ext))
				b, err := os.ReadFile(found[0])
				if err != nil {
					t.Fatal(err)
				}
				if cut {
					b = b[:len(b)/2]
				} else {
					for i := len(b) / 3; i < len(b)*2/3; i++ {
						b[i] ^= 0x55
					}
				}
				os.Remove(found[0])
				if err := os.WriteFile(found[0], b, 0o644); err != nil {
					t.Fatal(err)
				}
				tree, err := OpenGitTree(dir, full, Limits{})
				if err != nil {
					continue
				}
				// Whatever still reads is what git recorded.
				refused := 0
				fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, _ error) error {
					if !d.Type().IsRegular() {
						return nil
					}
					b, err := fs.ReadFile(tree, p)
					if err != nil {
						refused++
					} else if objectID("blob", b) != tree.nodes[p].id.String() {
						t.Errorf("%s %s %v: %s read wrong bytes", name, ext, cut, p)
					}
					return nil
				})
				if refused == 0 {
					t.Errorf("%s %s cut=%v: nothing refused", name, ext, cut)
				}
			}
		}
	}
}

// packEntry is one object of a hand-written pack.
type packEntry struct {
	id   string
	kind byte
	base string // the base id of a ref delta
	data []byte
}

func (r repo) pack(entries ...packEntry) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].id < entries[j].id })
	pack := []byte("PACK\x00\x00\x00\x02")
	pack = binary.BigEndian.AppendUint32(pack, uint32(len(entries)))
	var fanout [256]uint32
	var ids, offsets []byte
	for _, e := range entries {
		raw, _ := hex.DecodeString(e.id)
		ids = append(ids, raw...)
		for i := int(raw[0]); i < 256; i++ {
			fanout[i]++
		}
		offsets = binary.BigEndian.AppendUint32(offsets, uint32(len(pack)))
		n := len(e.data)
		c := e.kind<<4 | byte(n&15)
		for n >>= 4; n > 0; n >>= 7 {
			pack = append(pack, c|0x80)
			c = byte(n & 127)
		}
		pack = append(pack, c)
		if e.kind == packRefDelta {
			base, _ := hex.DecodeString(e.base)
			pack = append(pack, base...)
		}
		pack = append(pack, deflate(e.data)...)
	}
	idx := []byte("\xfftOc\x00\x00\x00\x02")
	for _, n := range fanout {
		idx = binary.BigEndian.AppendUint32(idx, n)
	}
	idx = append(append(append(idx, ids...), make([]byte, 4*len(entries))...), offsets...)
	r.write("objects/pack/pack-t.pack", append(pack, make([]byte, 20)...))
	r.write("objects/pack/pack-t.idx", append(idx, make([]byte, 40)...))
}

// grow is a delta that copies the base and appends one byte.
func grow(base []byte, c byte) []byte {
	d := binary.AppendUvarint(nil, uint64(len(base)))
	d = binary.AppendUvarint(d, uint64(len(base)+1))
	return append(d, 0x90, byte(len(base)), 1, c)
}

func TestGitTreeLimitsSizeAndDeltaDepth(t *testing.T) {
	r := newRepo(t)
	a, b, c := []byte("0123456789"), []byte("0123456789b"), []byte("0123456789bc")
	tree := r.object("tree", treeEntryBytes("100644", "f", objectID("blob", c)))
	r.pack(
		packEntry{id: objectID("blob", a), kind: 3, data: a},
		packEntry{id: objectID("blob", b), kind: packRefDelta, base: objectID("blob", a), data: grow(a, 'b')},
		packEntry{id: objectID("blob", c), kind: packRefDelta, base: objectID("blob", b), data: grow(b, 'c')},
	)
	read := func(l Limits) ([]byte, error) {
		got, err := OpenGitTree(r.dir, tree, l)
		if err != nil {
			return nil, err
		}
		return fs.ReadFile(got, "f")
	}
	if got, err := read(Limits{MaxDeltaDepth: 2}); err != nil || !bytes.Equal(got, c) {
		t.Fatalf("depth 2: %q %v", got, err)
	}
	if _, err := read(Limits{MaxDeltaDepth: 1}); !errors.Is(err, ErrLimit) {
		t.Errorf("depth 1: %v", err)
	}
	// The limit holds for the tree, which is longer than the file.
	if _, err := read(Limits{MaxObjectBytes: 11}); !errors.Is(err, ErrLimit) {
		t.Errorf("size: %v", err)
	}
	if _, err := read(Limits{MaxEntries: -1}); err == nil {
		t.Error("a negative limit was accepted")
	}
	// A ref delta cycle ends at the depth limit.
	x, y := objectID("blob", []byte("x")), objectID("blob", []byte("y"))
	cycle := r.object("tree", treeEntryBytes("100644", "f", x))
	r.pack(
		packEntry{id: x, kind: packRefDelta, base: y, data: grow(a, 'b')},
		packEntry{id: y, kind: packRefDelta, base: x, data: grow(a, 'b')},
	)
	got, err := OpenGitTree(r.dir, cycle, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.ReadFile(got, "f"); !errors.Is(err, ErrLimit) {
		t.Errorf("cycle: %v", err)
	}
	// Shared subtrees multiply paths, which the entry limit bounds.
	id := r.object("tree", treeEntryBytes("100644", "f", x))
	for range 8 {
		id = r.object("tree", append(treeEntryBytes("40000", "a", id), treeEntryBytes("40000", "b", id)...))
	}
	if _, err := OpenGitTree(r.dir, id, Limits{MaxEntries: 100}); !errors.Is(err, ErrLimit) {
		t.Errorf("entries: %v", err)
	}
}

func TestGitTreeErrorsCarryNoHostPath(t *testing.T) {
	r := newRepo(t)
	id := objectID("blob", []byte("x\n"))
	tree := r.object("tree", treeEntryBytes("100644", "f", id))
	// A link to itself cannot be opened by any user.
	loop := func(name string) {
		p := filepath.Join(r.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Base(p), p); err != nil {
			t.Skip(err)
		}
	}
	loop("objects/" + id[:2] + "/" + id[2:])
	got, err := OpenGitTree(r.dir, tree, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, err error) {
		t.Helper()
		var pe *fs.PathError
		if err == nil || strings.Contains(err.Error(), r.dir) {
			t.Errorf("%s: %v", what, err)
		}
		for errors.As(err, &pe) {
			if strings.Contains(pe.Path, r.dir) {
				t.Errorf("%s wraps a host path: %v", what, pe)
			}
			err = pe.Err
		}
	}
	_, err = got.ReadFile("f")
	check("read", err)
	_, err = got.Lstat("f")
	check("lstat", err)
	// A pack that is gone, and an index that cannot be opened.
	r.pack(packEntry{id: id, kind: 3, data: []byte("x\n")})
	if err := os.Remove(filepath.Join(r.dir, "objects", "pack", "pack-t.pack")); err != nil {
		t.Fatal(err)
	}
	if got, err = OpenGitTree(r.dir, tree, Limits{}); err != nil {
		t.Fatal(err)
	}
	_, err = got.ReadFile("f")
	check("pack read", err)
	_, err = got.Lstat("f")
	check("pack lstat", err)
	loop("objects/pack/pack-u.idx")
	_, err = OpenGitTree(r.dir, tree, Limits{})
	check("open", err)
}
