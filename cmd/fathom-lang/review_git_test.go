package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// looseRepo is a repository of loose objects, built without a git binary.
type looseRepo struct {
	t   *testing.T
	dir string
}

func (r looseRepo) write(name string, b []byte) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, b, 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r looseRepo) object(kind string, content []byte) string {
	full := append(fmt.Appendf(nil, "%s %d\x00", kind, len(content)), content...)
	sum := sha1.Sum(full)
	id := hex.EncodeToString(sum[:])
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	z.Write(full)
	z.Close()
	r.write("objects/"+id[:2]+"/"+id[2:], packed.Bytes())
	return id
}

// tree stores files, whose names use at most one directory level.
func (r looseRepo) tree(files map[string]string) string {
	var entries []byte
	add := func(mode, name, id string) {
		raw, _ := hex.DecodeString(id)
		entries = append(append(entries, mode+" "+name+"\x00"...), raw...)
	}
	subs := map[string]map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if dir, base, ok := strings.Cut(name, "/"); ok {
			if subs[dir] == nil {
				subs[dir] = map[string]string{}
			}
			subs[dir][base] = files[name]
			continue
		}
		add("100644", name, r.object("blob", []byte(files[name])))
	}
	for _, dir := range slices.Sorted(maps.Keys(subs)) {
		add("40000", dir, r.tree(subs[dir]))
	}
	return r.object("tree", entries)
}

func (r looseRepo) commit(files map[string]string, parents ...string) string {
	text := "tree " + r.tree(files) + "\n"
	for _, p := range parents {
		text += "parent " + p + "\n"
	}
	return r.object("commit", []byte(text+"\nm\n"))
}

type reviewSections struct {
	Header struct {
		Complete bool              `json:"complete"`
		Refused  map[string]string `json:"refused"`
	} `json:"header"`
	Files      json.RawMessage `json:"files"`
	Symbols    json.RawMessage `json:"symbols"`
	Tests      json.RawMessage `json:"tests"`
	Hazards    json.RawMessage `json:"hazards"`
	Provenance *provenance     `json:"provenance"`
}

func runReviewSections(t *testing.T, args ...string) (reviewSections, int) {
	t.Helper()
	out, errw, code := runCmd(t, append([]string{"review"}, args...)...)
	var got reviewSections
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v: %d %v %s %s", args, code, err, out, errw)
	}
	return got, code
}

func TestReviewGitMatchesDirectories(t *testing.T) {
	before := map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n",
		"p/a.go":      "package p\n\nfunc A() int { return 1 }\n\nfunc Gone() {}\n",
		"p/a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n",
		"main.tf":     "resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"one\"\n}\n",
	}
	after := maps.Clone(before)
	after["p/a.go"] = "package p\n\nfunc A(n int) int { return n }\n"
	after["main.tf"] = "resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"two\"\n}\n"
	delete(after, "p/a_test.go")

	r := looseRepo{t, t.TempDir()}
	first := r.commit(before)
	head := r.commit(after, first)
	// git stash create makes a commit of the tracked changes over HEAD and the
	// index. No ref names it.
	edited := maps.Clone(after)
	edited["p/a.go"] = "package p\n\nfunc A(n int) int { return n + 1 }\n\nfunc New() {}\n"
	stash := r.commit(edited, head, r.commit(after, head))
	r.write("HEAD", []byte("ref: refs/heads/main\n"))
	r.write("refs/heads/main", []byte(head+"\n"))

	directory := func(files map[string]string) string {
		d := looseRepo{t, t.TempDir()}
		for name, content := range files {
			d.write(name, []byte(content))
		}
		return d.dir
	}
	for _, c := range []struct {
		old, new       string
		oldSet, newSet map[string]string
	}{
		{"HEAD~1", "HEAD", before, after},
		{first[:7], "main", before, after},
		{"HEAD", stash, after, edited},
		{"HEAD", stash[:9], after, edited},
	} {
		got, code := runReviewSections(t, "-git", r.dir, c.old, c.new)
		want, wantCode := runReviewSections(t, directory(c.oldSet), directory(c.newSet))
		if code != 0 || wantCode != 0 || !got.Header.Complete {
			t.Fatalf("%s %s: exit %d, directories %d", c.old, c.new, code, wantCode)
		}
		for name, pair := range map[string][2]json.RawMessage{
			"files": {got.Files, want.Files}, "symbols": {got.Symbols, want.Symbols},
			"tests": {got.Tests, want.Tests}, "hazards": {got.Hazards, want.Hazards},
		} {
			if !bytes.Equal(pair[0], pair[1]) {
				t.Errorf("%s %s: %s differ:\n%s\n%s", c.old, c.new, name, pair[0], pair[1])
			}
		}
		gotHeader, _ := json.Marshal(got.Provenance)
		wantHeader, _ := json.Marshal(want.Provenance)
		if !bytes.Equal(gotHeader, wantHeader) {
			t.Errorf("%s %s: provenance differs:\n%s\n%s", c.old, c.new, gotHeader, wantHeader)
		}
	}

	out, _, code := runCmd(t, "treedelta", "-git", r.dir, "HEAD~0", "HEAD")
	if code != 0 {
		t.Errorf("treedelta HEAD~0: %d %s", code, out)
	}
	for side, args := range map[string][]string{"old": {"nope", "HEAD"}, "new": {"HEAD", "HEAD~9"}} {
		got, code := runReviewSections(t, append([]string{"-git", r.dir}, args...)...)
		if code != 1 || got.Header.Complete || got.Header.Refused[side] != "git-not-found" {
			t.Errorf("%v: exit %d refused %v", args, code, got.Header.Refused)
		}
	}
	for _, args := range [][]string{
		{"-git", r.dir, "HEAD"},
		{"-git", r.dir, "-graph", "HEAD~1", "HEAD"},
		{"-git", r.dir, "-base", ".", "HEAD~1", "HEAD"},
		{"-git", r.dir, "-diff", "x", "HEAD~1", "HEAD"},
		{"-git", r.dir, "-base", ".", "-diff", "x"},
	} {
		if out, _, code := runCmd(t, append([]string{"review"}, args...)...); code != 2 || out != "" {
			t.Errorf("%v: %d %s", args, code, out)
		}
	}
}
