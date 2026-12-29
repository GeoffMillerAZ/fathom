package lang_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func cacheIdentity(version string) lang.ReaderIdentity {
	return lang.ComputeReaderIdentity(lang.ReaderIdentityInput{LibraryVersion: version, CatalogDigest: "sha256:c"})
}

func cacheEntries(t *testing.T, dir string) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(dir, "results", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// alterEntry renames symbol f to h in the one entry and signs it again, so a
// reading that comes from disk can be told from a cold one.
func alterEntry(t *testing.T, dir string) {
	t.Helper()
	entries := cacheEntries(t, dir)
	if len(entries) != 1 {
		t.Fatalf("%d entries, want 1", len(entries))
	}
	data, err := os.ReadFile(entries[0])
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(data), "\n")
	altered := strings.Replace(body, `"name":"f"`, `"name":"h"`, 1)
	if altered == body {
		t.Fatal("the entry names no symbol f")
	}
	sum := sha256.Sum256([]byte(altered))
	if err := os.WriteFile(entries[0], []byte(hex.EncodeToString(sum[:])+"\n"+altered), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestResultCacheServesFromDisk(t *testing.T) {
	ctx := context.Background()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dir := t.TempDir()
	c, err := lang.OpenResultCache(dir, cacheIdentity("v1"))
	if err != nil {
		t.Fatal(err)
	}
	f := lang.File{Path: "a.py", Src: []byte("def f():\n    pass\n")}
	if _, err := c.Extract(ctx, r, f); err != nil {
		t.Fatal(err)
	}
	alterEntry(t, dir)
	got, err := c.Extract(ctx, r, f)
	if err != nil || !slices.ContainsFunc(got.Symbols, func(s lang.Symbol) bool { return s.Name == "h" }) {
		t.Fatalf("the second read did not come from disk: %+v, %v", got.Symbols, err)
	}
}

// resultCorpus is this package's own sources and fixtures, and a file with a syntax error.
func resultCorpus(t *testing.T) []lang.File {
	t.Helper()
	files := []lang.File{
		{Path: "bad.py", Src: []byte("def f(:\n  g()\n")},
		{Path: "ok.py", Src: []byte("def f():\n    g()\n\ndef g():\n    pass\n")},
		{Path: "bytes.py", Src: []byte("def f():\n    return g('\xff')\n")},
	}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return err
		}
		src, err := os.ReadFile(p)
		files = append(files, lang.File{Path: filepath.ToSlash(p), Src: src})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestResultCacheReadsEqualColdReads(t *testing.T) {
	ctx := context.Background()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dir := t.TempDir()
	c, err := lang.OpenResultCache(dir, cacheIdentity("v1"))
	if err != nil {
		t.Fatal(err)
	}
	files := resultCorpus(t)
	stored := map[string]os.FileInfo{}
	for _, f := range files {
		cold, err := r.Extract(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(cold)
		for read := range 2 {
			got, err := c.Extract(ctx, r, f)
			if err != nil {
				t.Fatal(err)
			}
			if b, _ := json.Marshal(got); string(b) != string(want) || !reflect.DeepEqual(got, cold) {
				t.Fatalf("%s: cached read differs from the cold read", f.Path)
			}
			// A miss stores again, which renames a new file over the entry.
			for _, entry := range cacheEntries(t, dir) {
				info, err := os.Stat(entry)
				if err != nil {
					t.Fatal(err)
				}
				if was, ok := stored[entry]; ok && !os.SameFile(was, info) {
					t.Fatalf("%s: read %d rewrote an entry, so it was not served from disk", f.Path, read+1)
				}
				stored[entry] = info
			}
		}
	}
	if n := len(cacheEntries(t, dir)); n < len(files)/2 {
		t.Fatalf("%d entries for %d files: the cache is not being used", n, len(files))
	}
}

func TestResultCacheMissesOnAnyKeyChange(t *testing.T) {
	ctx := context.Background()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dir := t.TempDir()
	file := lang.File{Path: "a.py", Src: []byte("def f():\n    pass\n")}
	read := func(id lang.ReaderIdentity, r *lang.Reader, f lang.File, want int, what string) {
		t.Helper()
		c, err := lang.OpenResultCache(dir, id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Extract(ctx, r, f); err != nil {
			t.Fatal(err)
		}
		if n := len(cacheEntries(t, dir)); n != want {
			t.Fatalf("%s: %d entries, want %d", what, n, want)
		}
	}
	base := lang.ReaderIdentityInput{LibraryVersion: "v1", CatalogDigest: "sha256:c"}
	read(lang.ComputeReaderIdentity(base), r, file, 1, "first")
	read(lang.ComputeReaderIdentity(base), r, file, 1, "repeat")
	n := 1
	for what, change := range map[string]func(*lang.ReaderIdentityInput){
		"version": func(in *lang.ReaderIdentityInput) { in.LibraryVersion = "v2" },
		"matrix":  func(in *lang.ReaderIdentityInput) { in.Matrix = r.CapabilityMatrix() },
		"catalog": func(in *lang.ReaderIdentityInput) { in.CatalogDigest = "sha256:d" },
		"options": func(in *lang.ReaderIdentityInput) { in.Options = map[string]string{"a": "b"} },
	} {
		in := base
		change(&in)
		n++
		read(lang.ComputeReaderIdentity(in), r, file, n, what)
	}
	id := lang.ComputeReaderIdentity(base)
	read(id, r, lang.File{Path: "b.py", Src: file.Src}, n+1, "path")
	read(id, r, lang.File{Path: "a.py", Src: []byte("x = 1\n")}, n+2, "content")
	read(id, r, lang.File{Path: "a.py", Src: file.Src, Siblings: []string{"z.py"}}, n+3, "siblings")
	low, err := lang.New(lang.WithLimits(lang.Limits{MaxFileBytes: 1000}))
	if err != nil {
		t.Fatal(err)
	}
	defer low.Close()
	read(id, low, file, n+4, "limit")
	for i := range 2 {
		fsys := sampleFS(t)
		fsys["dialects/widget-spec/doc.json"].Data = append(fsys["dialects/widget-spec/doc.json"].Data, strings.Repeat("\n", i)...)
		pack, err := lang.New(lang.WithDialects(fsys))
		if err != nil {
			t.Fatal(err)
		}
		defer pack.Close()
		read(id, pack, file, n+5+i, "pack")
	}
	read(cacheIdentity(""), r, lang.File{Path: "c.py", Src: file.Src}, n+6, "unknown identity")
}

func TestResultCacheCorruptEntryIsAMiss(t *testing.T) {
	ctx := context.Background()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dir := t.TempDir()
	c, err := lang.OpenResultCache(dir, cacheIdentity("v1"))
	if err != nil {
		t.Fatal(err)
	}
	f := lang.File{Path: "a.py", Src: []byte("def f():\n    pass\n")}
	cold, err := c.Extract(ctx, r, f)
	if err != nil {
		t.Fatal(err)
	}
	entry := cacheEntries(t, dir)[0]
	good, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "junk", strings.Replace(string(good), `"f"`, `"h"`, 1)} {
		if err := os.WriteFile(entry, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := c.Extract(ctx, r, f)
		if err != nil || !reflect.DeepEqual(got, cold) {
			t.Fatalf("a corrupt entry was served: %v", err)
		}
		if b, _ := os.ReadFile(entry); string(b) != string(good) {
			t.Fatal("the corrupt entry was not rewritten")
		}
	}
	if _, err := lang.OpenResultCache("relative", cacheIdentity("v1")); err == nil {
		t.Fatal("a relative directory was accepted")
	}
}

func TestResultCacheContextIsScoped(t *testing.T) {
	dir := t.TempDir()
	cache, err := lang.OpenResultCache(dir, cacheIdentity("v1"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	file := lang.File{Path: "a.py", Src: []byte("def f():\n    pass\n")}
	ctx := lang.WithResultCache(t.Context(), cache)
	read := func(ctx context.Context, r *lang.Reader) string {
		t.Helper()
		result, err := r.Extract(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range result.Symbols {
			if s.Name == "h" || s.Name == "f" {
				return s.Name
			}
		}
		t.Fatal("function missing")
		return ""
	}
	if read(ctx, r) != "f" {
		t.Fatal("bad cold read")
	}
	alterEntry(t, dir)
	if read(ctx, r) != "h" || read(lang.WithResultCache(ctx, nil), r) != "f" || read(t.Context(), r) != "f" {
		t.Fatal("cached answer did not stay in its context")
	}
	shorter, err := lang.New(lang.WithLimits(lang.Limits{ReadDeadline: lang.DefaultReadDeadline / 2}))
	if err != nil {
		t.Fatal(err)
	}
	defer shorter.Close()
	if read(ctx, shorter) != "f" {
		t.Fatal("another deadline reused a reading")
	}
}

func TestResultCacheRefusesRedirectedResults(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "results")); err != nil {
		t.Fatal(err)
	}
	if _, err := lang.OpenResultCache(dir, cacheIdentity("v1")); err == nil {
		t.Fatal("results directory can redirect cache writes")
	}
}
