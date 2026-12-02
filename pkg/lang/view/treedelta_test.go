package view

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func deltaOf(t *testing.T, oldFS, newFS fs.FS, opts DeltaOptions) DeltaResult {
	t.Helper()
	return TreeDelta(context.Background(), oldFS, newFS, opts)
}

func statuses(r DeltaResult) map[string]string {
	out := map[string]string{}
	for _, e := range r.Entries {
		out[e.Path] = e.Status
	}
	for _, m := range r.Moves {
		out[m.From] = "moved-from"
		out[m.To] = "moved-to"
	}
	return out
}

func TestLX42TreeDeltaClassesAndDeterminism(t *testing.T) {
	oldFS := fstest.MapFS{
		"keep.go":      {Data: []byte("package keep\n")},
		"edit.go":      {Data: []byte("package edit\n")},
		"gone.go":      {Data: []byte("package gone\n")},
		"from/move.go": {Data: []byte("package move\n")},
		"run.sh":       {Data: []byte("#!/bin/sh\n"), Mode: 0o644},
		"link":         {Mode: fs.ModeSymlink, Data: []byte("keep.go")},
		"swap":         {Data: []byte("keep.go")},
		".git/HEAD":    {Data: []byte("ref")},
	}
	newFS := fstest.MapFS{
		"keep.go":    {Data: []byte("package keep\n")},
		"edit.go":    {Data: []byte("package edit // changed\n")},
		"new.go":     {Data: []byte("package new\n")},
		"to/move.go": {Data: []byte("package move\n")},
		"run.sh":     {Data: []byte("#!/bin/sh\n"), Mode: 0o755},
		"link":       {Mode: fs.ModeSymlink, Data: []byte("edit.go")},
		"swap":       {Mode: fs.ModeSymlink, Data: []byte("keep.go")},
	}
	one := deltaOf(t, oldFS, newFS, DeltaOptions{Tree: TreeOptions{Workers: 1}})
	many := deltaOf(t, reverseLinkFS{reverseTreeFS{oldFS}, oldFS}, reverseLinkFS{reverseTreeFS{newFS}, newFS}, DeltaOptions{Tree: TreeOptions{Workers: 4}})
	a, _ := json.Marshal(one)
	b, _ := json.Marshal(many)
	if !bytes.Equal(a, b) {
		t.Fatalf("worker or directory order changed the delta\n%s\n%s", a, b)
	}
	want := map[string]string{
		"edit.go": "changed", "gone.go": "removed", "new.go": "added",
		"from/move.go": "moved-from", "to/move.go": "moved-to",
		"run.sh": "changed", "link": "changed", "swap": "changed",
	}
	if got := statuses(one); !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses %v, want %v", got, want)
	}
	if one.Counts.Unchanged != 1 || one.Counts.Moved != 1 || one.Counts.Changed != 4 {
		t.Fatalf("counts %+v", one.Counts)
	}
	if one.Complete || !reflect.DeepEqual(one.Old.Skipped, []TreeSkip{{Path: ".git", Reason: "vcs-metadata", Subtree: true}}) {
		t.Fatalf("a root .git is a named skip that leaves the delta incomplete: %+v", one.Old)
	}
	if strings.Contains(string(a), "package") {
		t.Fatalf("output carries file text: %s", a)
	}
}

func TestLX42TreeDeltaIdenticalGroups(t *testing.T) {
	x := []byte("same\n")
	for _, tc := range []struct {
		name       string
		oldFS      fstest.MapFS
		newFS      fstest.MapFS
		k, m, held int
	}{
		{"1x2", fstest.MapFS{"a": {Data: x}}, fstest.MapFS{"b": {Data: x}, "c": {Data: x}}, 1, 2, 0},
		{"2x1", fstest.MapFS{"a": {Data: x}, "b": {Data: x}}, fstest.MapFS{"c": {Data: x}}, 2, 1, 0},
		{"2x2", fstest.MapFS{"a": {Data: x}, "b": {Data: x}}, fstest.MapFS{"c": {Data: x}, "d": {Data: x}}, 2, 2, 0},
		{"holder", fstest.MapFS{"a": {Data: x}, "keep": {Data: x}}, fstest.MapFS{"b": {Data: x}, "keep": {Data: x}}, 1, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := deltaOf(t, tc.oldFS, tc.newFS, DeltaOptions{})
			if len(r.Moves) != 0 || len(r.Groups) != 1 {
				t.Fatalf("want one group and no move: %+v", r)
			}
			g := r.Groups[0]
			if len(g.Removed) != tc.k || len(g.Added) != tc.m || g.Unchanged != tc.held {
				t.Fatalf("group %+v", g)
			}
			if r.Counts.Added != tc.m || r.Counts.Removed != tc.k {
				t.Fatalf("group paths stay added and removed: %+v", r.Counts)
			}
		})
	}
}

func TestLX42TreeDeltaResidualsAndRefusals(t *testing.T) {
	big := bytes.Repeat([]byte("x"), 9)
	oldFS := fstest.MapFS{
		"big":          {Data: big},
		"both":         {Data: big},
		"sub/.git":     {Data: []byte("gitdir: x")},
		"sub/file":     {Data: []byte("a")},
		"bad\x01name":  {Data: []byte("a")},
		"a[1]{b}(c)#d": {Data: []byte("a")},
	}
	newFS := fstest.MapFS{
		"big":          {Data: []byte("small")},
		"both":         {Data: big},
		"sub/file":     {Data: []byte("b")},
		"a[1]{b}(c)#d": {Data: []byte("b")},
	}
	r := deltaOf(t, oldFS, newFS, DeltaOptions{Tree: TreeOptions{MaxFileBytes: 8}})
	want := []DeltaResidual{
		{Path: `"bad\x01name"`, Reason: ResidualNameInvalid, Side: "old"},
		{Path: "big", Reason: ResidualOversize, Side: "old"},
		{Path: "both", Reason: ResidualOversize, Side: "both"},
		{Path: "sub", Reason: ResidualNestedRepo, Side: "old"},
		{Path: "sub/file", Reason: ResidualNestedRepo, Side: "old"},
	}
	if !reflect.DeepEqual(r.Residuals, want) {
		t.Fatalf("residuals %+v\nwant %+v", r.Residuals, want)
	}
	if got := statuses(r); !reflect.DeepEqual(got, map[string]string{"a[1]{b}(c)#d": "changed"}) {
		t.Fatalf("statuses %v", got)
	}
	if r.Complete {
		t.Fatal("residuals leave the delta incomplete")
	}
	// A nested repository could hold a copy: a rename beside it is a group.
	moved := deltaOf(t, fstest.MapFS{"sub/.git": {Data: []byte("x")}, "a": {Data: []byte("one")}},
		fstest.MapFS{"sub/.git": {Data: []byte("x")}, "b": {Data: []byte("one")}}, DeltaOptions{})
	if len(moved.Moves) != 0 || len(moved.Groups) != 1 || !moved.Groups[0].Unenumerated {
		t.Fatalf("move beside an unenumerated subtree: %+v", moved)
	}
	for _, tc := range []struct {
		name string
		opts TreeOptions
		want string
	}{
		{"files", TreeOptions{MaxFiles: 2}, "file-limit"},
		{"entries", TreeOptions{MaxEntries: 2}, "inventory-limit"},
		{"bytes", TreeOptions{MaxBytes: 3}, "byte-limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			small := fstest.MapFS{"a": {Data: []byte("aa")}, "b": {Data: []byte("bb")}, "c": {Data: []byte("cc")}}
			r := deltaOf(t, small, fstest.MapFS{}, DeltaOptions{Tree: tc.opts})
			if r.Complete || r.Old.Refused != tc.want || len(r.Entries) != 0 || r.Counts.Unchanged != 0 {
				t.Fatalf("refusal %+v", r)
			}
		})
	}
}

// reverseLinkFS lists directories in reverse and keeps the symlink reads of
// the filesystem it wraps.
type reverseLinkFS struct {
	reverseTreeFS
	links fs.ReadLinkFS
}

func (r reverseLinkFS) ReadLink(name string) (string, error)   { return r.links.ReadLink(name) }
func (r reverseLinkFS) Lstat(name string) (fs.FileInfo, error) { return r.links.Lstat(name) }

// deniedRootFS refuses to open its root.
type deniedRootFS struct{ fstest.MapFS }

func (d deniedRootFS) Open(name string) (fs.File, error) {
	if name == "." {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return d.MapFS.Open(name)
}

// brokenRootFS lists part of its root, then fails the root ReadDir.
type brokenRootFS struct{ fstest.MapFS }

func (b brokenRootFS) Open(name string) (fs.File, error) {
	f, err := b.MapFS.Open(name)
	if err != nil || name != "." {
		return f, err
	}
	return &brokenDir{ReadDirFile: f.(fs.ReadDirFile)}, nil
}

type brokenDir struct {
	fs.ReadDirFile
	calls int
}

func (d *brokenDir) ReadDir(n int) ([]fs.DirEntry, error) {
	d.calls++
	if d.calls > 1 {
		return nil, fs.ErrPermission
	}
	return d.ReadDirFile.ReadDir(1)
}

// Round 2 item 1: an unreadable root refuses the delta; it decides nothing.
func TestLX42TreeDeltaUnreadableRootRefuses(t *testing.T) {
	newFS := fstest.MapFS{"a": {Data: []byte("one")}}
	for _, tc := range []struct {
		name  string
		oldFS fs.FS
	}{
		{"open", deniedRootFS{fstest.MapFS{"z": {Data: []byte("z")}}}},
		{"partial-readdir", brokenRootFS{fstest.MapFS{"k": {Data: []byte("k")}, "z": {Data: []byte("z")}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := deltaOf(t, tc.oldFS, newFS, DeltaOptions{})
			if r.Complete || r.Old.Refused != ResidualUnreadable || len(r.Entries) != 0 || len(r.Moves) != 0 ||
				len(r.Groups) != 0 || len(r.Residuals) != 0 || r.Counts.Added != 0 || r.Counts.Unchanged != 0 {
				t.Fatalf("unreadable root must refuse: %+v", r)
			}
		})
	}
}

// Round 2 item 2: a vcs-metadata skip below the root may hold the moved
// identity, so a rename beside it is an unenumerated group; a .git entry
// directly under the root does not block the move.
func TestLX42TreeDeltaVCSSkipHidesMove(t *testing.T) {
	one := []byte("one")
	for _, dir := range []string{".svn", ".hg", ".bzr", ".git"} {
		t.Run(dir, func(t *testing.T) {
			r := deltaOf(t, fstest.MapFS{"a": {Data: one}, "x/" + dir + "/k": {Data: one}},
				fstest.MapFS{"b": {Data: one}, "x/" + dir + "/k": {Data: one}}, DeltaOptions{})
			if len(r.Moves) != 0 || len(r.Groups) != 1 || !r.Groups[0].Unenumerated {
				t.Fatalf("move beside a nested %s skip: %+v", dir, r)
			}
			if got := statuses(r); !reflect.DeepEqual(got, map[string]string{"a": DeltaRemoved, "b": DeltaAdded}) {
				t.Fatalf("statuses %v", got)
			}
		})
	}
	t.Run("root-.git", func(t *testing.T) {
		r := deltaOf(t, fstest.MapFS{"a": {Data: one}, ".git/k": {Data: one}},
			fstest.MapFS{"b": {Data: one}, ".git/k": {Data: one}}, DeltaOptions{})
		if len(r.Moves) != 1 || r.Moves[0].From != "a" || r.Moves[0].To != "b" || len(r.Groups) != 0 {
			t.Fatalf("rename beside the root .git stays a move: %+v", r)
		}
	})
}
