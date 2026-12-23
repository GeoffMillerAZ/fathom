package lang

import (
	"archive/zip"
	"bytes"
	"embed"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

// embedAPI embeds the api snapshot directory, so the digest is checked over an
// embed.FS of real files.
//
//go:embed testdata/api
var embedAPI embed.FS

// treePaths are the paths generated trees draw from. "a-c" sorts before "a/x"
// as a full path but after "a" as a directory walk, so the sort is tested.
var treePaths = []string{"a-c", "a.txt", "z", "a/x", "a/y", "b/x", "b/y"}

// randomTree draws a non-empty subset of treePaths with non-empty contents
// and an executable bit on about one file in three.
func randomTree(rng *rand.Rand) fstest.MapFS {
	tree := fstest.MapFS{}
	for _, name := range treePaths {
		if rng.IntN(3) == 0 {
			continue
		}
		data := make([]byte, 1+rng.IntN(32))
		for i := range data {
			data[i] = byte(rng.IntN(256))
		}
		mode := fs.FileMode(0o644)
		if rng.IntN(3) == 0 {
			mode = 0o755
		}
		tree[name] = &fstest.MapFile{Data: data, Mode: mode}
	}
	if len(tree) == 0 {
		tree["z"] = &fstest.MapFile{Data: []byte("z")}
	}
	return tree
}

// reversedFS lists every directory in reverse order, so a digest that
// depends on listing order fails.
type reversedFS struct{ fstest.MapFS }

func (r reversedFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(r.MapFS, name)
	slices.Reverse(entries)
	return entries, err
}

func mustDigest(t *testing.T, fsys fs.FS) string {
	t.Helper()
	sum, err := DigestTree(fsys)
	if err != nil {
		t.Fatalf("DigestTree: %v", err)
	}
	return sum
}

func mustEntries(t *testing.T, fsys fs.FS) []treeEntry {
	t.Helper()
	entries, err := treeEntries(fsys)
	if err != nil {
		t.Fatalf("treeEntries: %v", err)
	}
	return entries
}

// TestDigestTreeProperties checks, over generated trees, that one changed byte
// changes exactly that file's digest and the tree digest, that a rename
// changes the tree digest, and that listing order changes nothing.
func TestDigestTreeProperties(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	for trial := range 200 {
		tree := randomTree(rng)
		base := mustDigest(t, tree)
		baseEntries := mustEntries(t, tree)
		names := slices.Sorted(maps.Keys(tree))

		name := names[rng.IntN(len(names))]
		changed := maps.Clone(tree)
		file := *changed[name]
		data := bytes.Clone(file.Data)
		data[rng.IntN(len(data))] ^= 0x5a
		file.Data = data
		changed[name] = &file
		if got := mustDigest(t, changed); got == base {
			t.Fatalf("trial %d: byte change in %s left the tree digest unchanged", trial, name)
		}
		changedEntries := mustEntries(t, changed)
		if len(changedEntries) != len(baseEntries) {
			t.Fatalf("trial %d: byte change altered the entry count", trial)
		}
		var differ []string
		for i := range baseEntries {
			if baseEntries[i].sum != changedEntries[i].sum || baseEntries[i].mode != changedEntries[i].mode {
				differ = append(differ, changedEntries[i].path)
			}
		}
		if !slices.Equal(differ, []string{name}) {
			t.Fatalf("trial %d: byte change in %s moved digests of %v", trial, name, differ)
		}

		renamed := maps.Clone(tree)
		renamed["moved/"+name] = renamed[name]
		delete(renamed, name)
		if got := mustDigest(t, renamed); got == base {
			t.Fatalf("trial %d: rename of %s left the tree digest unchanged", trial, name)
		}

		if got := mustDigest(t, reversedFS{tree}); got != base {
			t.Fatalf("trial %d: listing order changed the tree digest", trial)
		}
	}
}

// TestDigestTreeFileSystemsAgree checks that a directory, a zip file system
// and an in-memory file system of the same files digest the same.
func TestDigestTreeFileSystemsAgree(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	for range 20 {
		tree := randomTree(rng)
		dir := t.TempDir()
		var archive bytes.Buffer
		zw := zip.NewWriter(&archive)
		for _, name := range slices.Sorted(maps.Keys(tree)) {
			file := tree[name]
			full := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, file.Data, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(full, file.Mode); err != nil {
				t.Fatal(err)
			}
			hdr := &zip.FileHeader{Name: name, Method: zip.Store}
			hdr.SetMode(file.Mode)
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(file.Data); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
		if err != nil {
			t.Fatal(err)
		}
		want := mustDigest(t, tree)
		if got := mustDigest(t, os.DirFS(dir)); got != want {
			t.Fatalf("os.DirFS digest %s, want %s", got, want)
		}
		if got := mustDigest(t, zr); got != want {
			t.Fatalf("zip digest %s, want %s", got, want)
		}
	}

	// embed.FS reports every file as 0444, so it agrees with a directory only
	// while the tree has no executable file.
	sub, err := fs.Sub(embedAPI, "testdata/api")
	if err != nil {
		t.Fatal(err)
	}
	copied := fstest.MapFS{}
	if err := fs.WalkDir(sub, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(sub, name)
		if err != nil {
			return err
		}
		copied[name] = &fstest.MapFile{Data: data, Mode: 0o644}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	embedWant := mustDigest(t, copied)
	if got := mustDigest(t, sub); got != embedWant {
		t.Fatalf("embed.FS digest %s, want %s", got, embedWant)
	}
	dir := t.TempDir()
	for name, file := range copied {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, file.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := mustDigest(t, os.DirFS(dir)); got != embedWant {
		t.Fatalf("os.DirFS digest %s of the embedded files, want %s", got, embedWant)
	}
	// An executable file is the one case where the two must differ.
	first := slices.Sorted(maps.Keys(copied))[0]
	if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(first)), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := mustDigest(t, os.DirFS(dir)); got == embedWant {
		t.Fatal("an executable file left os.DirFS equal to embed.FS, which reads it as regular")
	}
}

// TestDigestTreeSymlinkTargetText checks that a symlink digests its target
// text, so retargeting it changes the tree digest.
func TestDigestTreeSymlinkTargetText(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "real"), []byte("same"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	first := mustDigest(t, os.DirFS(dir))
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", link); err != nil {
		t.Fatal(err)
	}
	if got := mustDigest(t, os.DirFS(dir)); got == first {
		t.Fatal("retargeted symlink left the tree digest unchanged")
	}
}

// TestDigestTreeRefusesOtherKinds checks that an entry that is neither a
// regular file nor a symlink fails the digest instead of being skipped.
func TestDigestTreeRefusesOtherKinds(t *testing.T) {
	fsys := fstest.MapFS{
		"ok":   {Data: []byte("x")},
		"pipe": {Mode: fs.ModeNamedPipe},
	}
	if _, err := DigestTree(fsys); err == nil {
		t.Fatal("DigestTree accepted a named pipe")
	}
}
