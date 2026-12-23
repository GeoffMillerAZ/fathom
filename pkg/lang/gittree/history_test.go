package gittree

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

type repoWriter struct {
	t      *testing.T
	dir    string
	packed map[oid][]byte
}

func newWriter(t *testing.T) *repoWriter {
	r := &repoWriter{t: t, dir: t.TempDir(), packed: map[oid][]byte{}}
	r.file("objects/pack/keep", "")
	return r
}

func (r *repoWriter) file(name, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func squeeze(b []byte) string {
	var out bytes.Buffer
	z := zlib.NewWriter(&out)
	z.Write(b)
	z.Close()
	return out.String()
}

func commitID(kind, content string) oid {
	return sha1.Sum(fmt.Appendf(nil, "%s %d\x00%s", kind, len(content), content))
}

func (r *repoWriter) loose(kind, content string) string {
	id := commitID(kind, content).String()
	r.file("objects/"+id[:2]+"/"+id[2:], squeeze(fmt.Appendf(nil, "%s %d\x00%s", kind, len(content), content)))
	return id
}

// pack keeps a commit for the one pack flush writes.
func (r *repoWriter) pack(content string) string {
	id := commitID("commit", content)
	r.packed[id] = []byte(content)
	return id.String()
}

// flush writes the kept commits as a pack and its version 2 index.
func (r *repoWriter) flush() {
	ids := make([]oid, 0, len(r.packed))
	for id := range r.packed {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b oid) int { return bytes.Compare(a[:], b[:]) })
	data := []byte("PACK\x00\x00\x00\x02")
	data = binary.BigEndian.AppendUint32(data, uint32(len(ids)))
	var fanout [256]uint32
	var names, crcs, offsets []byte
	for _, id := range ids {
		for i := int(id[0]); i < 256; i++ {
			fanout[i]++
		}
		names = append(names, id[:]...)
		crcs = binary.BigEndian.AppendUint32(crcs, 0)
		offsets = binary.BigEndian.AppendUint32(offsets, uint32(len(data)))
		n := len(r.packed[id])
		head := byte(1<<4) | byte(n&15)
		for n >>= 4; n > 0; n >>= 7 {
			data = append(data, head|0x80)
			head = byte(n & 127)
		}
		data = append(append(data, head), squeeze(r.packed[id])...)
	}
	index := []byte("\xfftOc\x00\x00\x00\x02")
	for _, n := range fanout {
		index = binary.BigEndian.AppendUint32(index, n)
	}
	index = append(append(append(index, names...), crcs...), offsets...)
	r.file("objects/pack/p.pack", string(data))
	r.file("objects/pack/p.idx", string(append(index, make([]byte, 40)...)))
}

// commit is a commit with a multi-line signature header and a message that
// looks like a parent line.
func commit(n int, parents ...string) string {
	var b strings.Builder
	b.WriteString("tree " + emptyTree + "\n")
	for _, p := range parents {
		b.WriteString("parent " + p + "\n")
	}
	fmt.Fprintf(&b, "author a <a@b> %d +0000\ncommitter a <a@b> %d +0000\n", 1000-n, 1000-n)
	fmt.Fprintf(&b, "gpgsig -----BEGIN-----\n \n parent %s\n -----END-----\n\nparent %s\n%d\n", emptyTree, emptyTree, n)
	return b.String()
}

// line builds c0 <- c1 <- c2(merge of side) <- c3.
func line(r *repoWriter) (ids []string, side string) {
	c0 := r.loose("commit", commit(0))
	c1 := r.pack(commit(1, c0))
	side = r.loose("commit", commit(9, c0))
	c2 := r.loose("commit", commit(2, c1, side))
	c3 := r.pack(commit(3, c2))
	r.flush()
	return []string{c0, c1, c2, c3}, side
}

func TestListFirstParents(t *testing.T) {
	r := newWriter(t)
	c, side := line(r)
	tag := r.loose("tag", "object "+c[3]+"\ntype commit\ntag v\n\nm\n")
	r.file("refs/heads/main", c[3]+"\n")
	r.file("packed-refs", "# pack-refs\n"+tag+" refs/tags/v\n"+c[0]+" refs/tags/base\n")
	for _, newRev := range []string{c[3], "main", "v", tag} {
		chain, err := ListFirstParents(r.dir, "base", newRev, Limits{})
		if err != nil {
			t.Fatalf("%s: %v", newRev, err)
		}
		if chain.Old != c[0] || !slices.Equal(chain.Commits, c[1:]) {
			t.Errorf("%s: %s %v, want %v", newRev, chain.Old, chain.Commits, c)
		}
		if tree, err := chain.Open(c[1]); err == nil && tree.TreeID() != emptyTree {
			t.Errorf("tree %s", tree.TreeID())
		}
	}
	if chain, err := ListFirstParents(r.dir, c[3], c[3], Limits{}); err != nil || len(chain.Commits) != 0 {
		t.Errorf("empty range: %v %v", chain, err)
	}
	refused := func(name, oldRev string, limits Limits, want error) {
		t.Helper()
		chain, err := ListFirstParents(r.dir, oldRev, c[3], limits)
		if chain != nil || !errors.Is(err, want) {
			t.Errorf("%s: %v %v, want %v", name, chain, err, want)
		}
	}
	refused("second parent", side, Limits{}, ErrNotFirstParent)
	refused("limit", c[0], Limits{MaxCommits: 2}, ErrLimit)
	refused("unknown name", "nothing", Limits{}, ErrNotFound)
	refused("absent old", strings.Repeat("1", 40), Limits{}, ErrNotFound)

	r.file("shallow", c[2]+"\n")
	refused("boundary", c[0], Limits{}, ErrShallow)
	refused("boundary, absent old", strings.Repeat("1", 40), Limits{}, ErrShallow)
	if _, err := ListFirstParents(r.dir, c[2], c[3], Limits{}); err != nil {
		t.Errorf("old on the boundary: %v", err)
	}
	os.Remove(filepath.Join(r.dir, "shallow"))

	for _, file := range [][2]string{
		{"refs/replace/" + c[1], c[0] + "\n"}, {"info/grafts", c[3] + " " + c[0] + "\n"},
	} {
		r.file(file[0], file[1])
		refused(file[0], c[0], Limits{}, ErrReplaced)
		os.Remove(filepath.Join(r.dir, file[0]))
	}
	r.file("packed-refs", c[0]+" refs/replace/"+c[1]+"\n")
	refused("packed replace", c[0], Limits{}, ErrReplaced)
	os.Remove(filepath.Join(r.dir, "packed-refs"))

	os.Remove(filepath.Join(r.dir, "objects", c[2][:2], c[2][2:]))
	refused("missing object", c[0], Limits{}, ErrNotFound)

	// A linked worktree names its repository in a .git file.
	work := newWriter(t)
	work.dir = t.TempDir()
	main := newWriter(t)
	w, _ := line(main)
	work.file(".git", "gitdir: "+main.dir+"\n")
	if chain, err := ListFirstParents(work.dir, w[0], w[3], Limits{}); err != nil || len(chain.Commits) != 3 {
		t.Errorf("worktree: %v %v", chain, err)
	}
}

// revlist is one project's recorded commit graph and rev-list answers. A commit
// is its position, parents before children.
type revlist struct {
	Parents [][]int
	Ranges  []struct {
		Old, New int
		List     []int
	}
}

// TestFirstParentsAgreeWithRevList rebuilds each recorded graph with commits of
// its own, so no text of the project is kept, and compares every range with the
// list git rev-list --first-parent gave on the real repository.
func TestFirstParentsAgreeWithRevList(t *testing.T) {
	names, err := filepath.Glob("testdata/revlist/*.json.gz")
	if err != nil || len(names) < 3 {
		t.Fatalf("recorded projects: %v %v", names, err)
	}
	var commits, merges, ranges int
	for _, name := range names {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		z, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		var got revlist
		if err := json.NewDecoder(z).Decode(&got); err != nil {
			t.Fatal(err)
		}
		f.Close()
		r := newWriter(t)
		ids := make([]string, len(got.Parents))
		var packedRefs strings.Builder
		for i, parents := range got.Parents {
			named := make([]string, len(parents))
			for j, p := range parents {
				named[j] = ids[p]
			}
			if i%2 == 0 {
				ids[i] = r.loose("commit", commit(i, named...))
			} else {
				ids[i] = r.pack(commit(i, named...))
			}
		}
		r.flush()
		for i, c := range got.Ranges {
			tag := r.loose("tag", fmt.Sprintf("object %s\ntype commit\ntag r%d\n\nm\n", ids[c.New], i))
			fmt.Fprintf(&packedRefs, "%s refs/tags/r%d\n%s refs/heads/o%d\n", tag, i, ids[c.Old], i)
		}
		r.file("packed-refs", packedRefs.String())
		for i, c := range got.Ranges {
			chain, err := ListFirstParents(r.dir, fmt.Sprintf("o%d", i), fmt.Sprintf("r%d", i), Limits{})
			if err != nil {
				t.Errorf("%s range %d: %v", name, i, err)
				continue
			}
			want := make([]string, len(c.List))
			for j, n := range c.List {
				want[len(c.List)-1-j] = ids[n]
			}
			if !slices.Equal(chain.Commits, want) {
				t.Errorf("%s range %d: %d commits, want %d in rev-list order", name, i, len(chain.Commits), len(want))
			}
			ranges++
			commits += len(want)
			for _, n := range c.List {
				if len(got.Parents[n]) > 1 {
					merges++
				}
			}
		}
	}
	if commits < 5000 || merges < 500 || ranges < 20 {
		t.Errorf("graded %d commits, %d merges, %d ranges: under the bar", commits, merges, ranges)
	}
}
