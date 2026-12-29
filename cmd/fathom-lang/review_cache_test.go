package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestReviewResultCache(t *testing.T) {
	t.Setenv("FATHOM_LANG_TEST_VERSION", "v0.0.0-test")
	wasVersion := buildVersion
	buildVersion = func() string { return "v0.0.0-test" }
	t.Cleanup(func() { buildVersion = wasVersion })
	base := t.TempDir()
	old, newer := filepath.Join(base, "old"), filepath.Join(base, "new")
	for _, dir := range []string{old, newer} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeReviewTree(t, old, map[string]string{"a.py": "def f():\n    return 1\n"})
	writeReviewTree(t, newer, map[string]string{"a.py": "def f():\n    return 2\n"})
	for _, mode := range []string{"supervised", "processless"} {
		t.Run(mode, func(t *testing.T) {
			wasOS := hostOS
			if mode == "processless" {
				hostOS = "wasip1"
			}
			t.Cleanup(func() { hostOS = wasOS })
			cache := t.TempDir()
			runReview := func(cacheDir string) []byte {
				t.Helper()
				args := []string{"review"}
				if cacheDir != "" {
					args = append(args, "-result-cache", cacheDir)
				}
				args = append(args, old, newer)
				var out, stderr bytes.Buffer
				if code := run(context.Background(), args, nil, &out, &stderr); code != 0 {
					t.Fatalf("review exit %d: %s", code, stderr.String())
				}
				return out.Bytes()
			}
			cold := runReview("")
			for range 2 {
				if got := runReview(cache); !bytes.Equal(got, cold) {
					t.Fatal("cached review differs from cold review")
				}
			}
			entries, err := filepath.Glob(filepath.Join(cache, "results", "*.json"))
			if err != nil || len(entries) != 2 {
				t.Fatalf("cache entries = %d, err = %v; want 2", len(entries), err)
			}
			for _, entry := range entries {
				alterEntry(t, entry)
			}
			if got := runReview(cache); bytes.Equal(got, cold) {
				t.Fatal("review did not consume cached results")
			}
		})
	}
}
