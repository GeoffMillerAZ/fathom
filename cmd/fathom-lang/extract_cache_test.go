package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The supervised child is this test binary run again, so it takes the release
// name from the environment.
func init() {
	if v := os.Getenv("FATHOM_LANG_TEST_VERSION"); v != "" {
		buildVersion = func() string { return v }
	}
}

func TestExtractResultCache(t *testing.T) {
	t.Setenv("FATHOM_LANG_TEST_VERSION", "v0.0.0-test")
	was := buildVersion
	buildVersion = func() string { return "v0.0.0-test" }
	t.Cleanup(func() { buildVersion = was })
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.py"), []byte("def f():\n    g()\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := cmdExtract(context.Background(), append(args, "-root", root, "a.py"), nil, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	for name, mode := range map[string][]string{"supervised": nil, "in process": {"-in-process"}, "rows": {"-rows"}} {
		cache := t.TempDir()
		cold := read(mode...)
		args := append([]string{"-result-cache", cache}, mode...)
		for range 2 {
			if got := read(args...); got != cold {
				t.Errorf("%s: cached output differs from cold:\n%s\n%s", name, got, cold)
			}
		}
		if got, _ := filepath.Glob(filepath.Join(cache, "results", "*.json")); len(got) != 1 {
			t.Fatalf("%s: %d cache entries, want 1", name, len(got))
		} else {
			alterEntry(t, got[0])
		}
		if got := read(args...); got == cold || !strings.Contains(got, `"h"`) {
			t.Errorf("%s: the read did not come from the cache:\n%s", name, got)
		}
	}
}

// alterEntry renames symbol f to h in an entry and signs it again, so a
// reading that comes from disk can be told from a cold one.
func alterEntry(t *testing.T, name string) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(data), "\n")
	altered := strings.Replace(body, `"name":"f"`, `"name":"h"`, 1)
	if altered == body {
		t.Fatal("the entry names no symbol f")
	}
	sum := sha256.Sum256([]byte(altered))
	if err := os.WriteFile(name, []byte(hex.EncodeToString(sum[:])+"\n"+altered), 0o600); err != nil {
		t.Fatal(err)
	}
}
