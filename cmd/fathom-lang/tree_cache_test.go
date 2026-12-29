package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cacheTestBuild(t *testing.T) {
	t.Helper()
	t.Setenv("FATHOM_LANG_TEST_VERSION", "v0.0.0-test")
	was := buildVersion
	buildVersion = func() string { return "v0.0.0-test" }
	t.Cleanup(func() { buildVersion = was })
}

func TestKeptResultsNeverChangeAnAnswer(t *testing.T) {
	cacheTestBuild(t)
	root := t.TempDir()
	src := filepath.Join(root, "a.py")
	writeFile(t, src, "def f():\n    pass\n")
	writeFile(t, filepath.Join(root, "README.md"), "# Heading\n[link](a.py)\n")
	for _, args := range [][]string{{"find", "*"}, {"links"}, {"inventory"}, {"facts"}, {"sbom"}, {"closure", "-kinds", "links", "README.md"}} {
		t.Run(args[0], func(t *testing.T) {
			cache := t.TempDir()
			runVerb := func(cached bool) (string, int) {
				t.Helper()
				a := []string{args[0], "-root", root}
				if cached {
					a = append(a, "-result-cache", cache)
				}
				out, stderr, code := runGraph(t, append(a, args[1:]...)...)
				if code > 1 || out == "" || strings.Contains(out, cache) {
					t.Fatalf("%v: exit %d, stderr %.500s", a, code, stderr)
				}
				return out, code
			}
			for _, name := range []string{"f", "g"} {
				writeFile(t, src, "def "+name+"():\n    pass\n")
				cold, status := runVerb(false)
				for range 2 {
					if got, code := runVerb(true); code != status || got != cold {
						t.Fatalf("cache changed %s output or status after writing %s", args[0], name)
					}
				}
			}
			entries, _ := filepath.Glob(filepath.Join(cache, "results", "*.json"))
			if len(entries) != 3 {
				t.Fatalf("want both Python versions and Markdown cached, got %d", len(entries))
			}
		})
	}
}

func TestServeResultCacheIsStartupOnly(t *testing.T) {
	cacheTestBuild(t)
	root, digest := serveTree(t)
	dir, other := t.TempDir(), filepath.Join(t.TempDir(), "forbidden")
	request := func(args ...string) serveLine {
		t.Helper()
		msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "find", "params": map[string]any{"tree": digest, "args": args}})
		var out bytes.Buffer
		if err := cmdServe(t.Context(), []string{"-root", root, "-result-cache", dir}, bytes.NewReader(append(msg, '\n')), &out, nil); err != nil {
			t.Fatal(err)
		}
		var line serveLine
		if err := json.Unmarshal(out.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		return line
	}
	if got := request("A"); got.Result == nil || !strings.Contains(got.Result.Output, "a.go") {
		t.Fatal("no served answer")
	}
	if entries, _ := filepath.Glob(filepath.Join(dir, "results", "*.json")); len(entries) == 0 {
		t.Error("no cached files")
	}
	for _, args := range [][]string{{"-result-cache", other, "A"}, {"--result-cache=" + other, "A"}, {"-kind", "--", "-result-cache", other, "A"}} {
		if got := request(args...); got.Error == nil || got.Error.Data.Reason != "flag_not_served" {
			t.Errorf("served directory override %q: %+v", args, got)
		}
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatal("a request touched another cache")
	}
}

func TestTreeCacheReachesInProcessViews(t *testing.T) {
	cacheTestBuild(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.py"), "def f():\n    pass\n")
	writeFile(t, filepath.Join(root, "README.md"), "\x60f\x60\n")
	dir := t.TempDir()
	cold, _, _ := runGraph(t, "mentions", "-root", root)
	got, stderr, code := runGraph(t, "mentions", "-root", root, "-result-cache", dir)
	entries, _ := filepath.Glob(filepath.Join(dir, "results", "*.json"))
	if got != cold || code != 0 || len(entries) == 0 {
		t.Fatalf("mentions has %d cached files, exit %d: %.300s", len(entries), code, stderr)
	}
}

func TestServeKeepsOverlayOutOfCache(t *testing.T) {
	cacheTestBuild(t)
	root, base := serveTree(t)
	dir := t.TempDir()
	changes := map[string]any{"files": map[string][]byte{"app.py": []byte("def never_saved():\n    pass\n")}}
	digest := serveSession(t, root, overlayRequest(base, changes))[0].Result.Tree
	var in, out bytes.Buffer
	for i, r := range []map[string]any{overlayRequest(base, changes), {"method": "find", "params": map[string]any{"tree": digest, "args": []string{"never_saved"}}}} {
		r["jsonrpc"], r["id"] = "2.0", i
		if err := json.NewEncoder(&in).Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmdServe(t.Context(), []string{"-root", root, "-result-cache", dir}, &in, &out, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "never_saved") {
		t.Fatalf("did not read overlay: %.400s", out.String())
	}
	if entries, _ := filepath.Glob(filepath.Join(dir, "results", "*.json")); len(entries) != 0 {
		t.Fatal("overlay persisted")
	}
}

func TestTreeCacheStaysOutsideInputs(t *testing.T) {
	cacheTestBuild(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "x.go"), "package x\n")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, alias} {
		inside := filepath.Join(dir, "new", "cache")
		for _, args := range [][]string{{"find", "-result-cache", inside, "-root", root, "x"}, {"serve", "-root", root, "-result-cache", inside}, {"review", "-result-cache", inside, t.TempDir(), root}} {
			if _, _, code := runGraph(t, args...); code != 2 {
				t.Errorf("%s accepted a cache under its input", args[0])
			}
			if _, err := os.Stat(inside); !os.IsNotExist(err) {
				t.Fatal("the cache changed its input")
			}
		}
	}
}

func TestOtherTreeCacheFlags(t *testing.T) {
	cacheTestBuild(t)
	root := t.TempDir()
	rules := filepath.Join(t.TempDir(), "rules.json")
	writeFile(t, rules, boundaryTestRules)
	writeFile(t, filepath.Join(root, "a.ts"), "export function f() {}\n")
	writeFile(t, filepath.Join(root, "a.go"), "package a\nfunc F() {}\n")
	for _, args := range [][]string{
		{"boundaries", "-rules", rules, "-root", root},
		{"rollup", "-root", root},
		{"pathfilters", "-root", root, "-changed", "a.go"},
		{"needs", "-root", root, "-target", "a.ts"},
		{"bisect", "-predicate", "exported", root, root},
	} {
		t.Run(args[0], func(t *testing.T) {
			cold, stderr, status := runGraph(t, args...)
			if status > 1 || cold == "" {
				t.Fatalf("cold exit %d: %.180s", status, stderr)
			}
			cache := t.TempDir()
			for range 2 {
				got, stderr, code := runGraph(t, append([]string{args[0], "-result-cache", cache}, args[1:]...)...)
				if got != cold || code != status {
					t.Fatalf("cached exit %d: %.180s", code, stderr)
				}
			}
		})
	}
}

// Dossier invokes check with the root and a list of files. Its supervised child
// must carry the inherited cache, but the independent second read stays fresh.
func TestCheckInheritsDossierCache(t *testing.T) {
	cacheTestBuild(t)
	root, cache := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package example\nfunc F() {}\n")
	args := []string{"-root", root, "--", "a.go"}
	var cold, warm bytes.Buffer
	if err := cmdCheck(t.Context(), args, nil, &cold); err != nil {
		t.Fatal(err)
	}
	flags := flag.NewFlagSet("dossier", flag.ContinueOnError)
	open := treeCacheFlag(flags)
	flags.String("root", ".", "")
	if err := flags.Parse([]string{"-root", root, "-result-cache", cache}); err != nil {
		t.Fatal(err)
	}
	ctx, err := open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := cmdCheck(ctx, args, nil, &warm); err != nil || !bytes.Equal(cold.Bytes(), warm.Bytes()) {
		t.Fatalf("changed check output: %v, %s", err, warm.Bytes())
	}
	if entries, _ := filepath.Glob(filepath.Join(cache, "results", "*.json")); len(entries) != 1 {
		t.Fatalf("check wrote %d file readings, want one", len(entries))
	}
}
