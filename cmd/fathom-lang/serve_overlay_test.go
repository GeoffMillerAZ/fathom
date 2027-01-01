package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// serveSession runs the request lines in one serve session and returns one answer line each.
func serveSession(t *testing.T, root string, requests ...map[string]any) []serveLine {
	t.Helper()
	var in, out, errw bytes.Buffer
	for i, r := range requests {
		r["jsonrpc"], r["id"] = "2.0", i
		if err := json.NewEncoder(&in).Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	if code := run(t.Context(), []string{"serve", "-root", root}, &in, &out, &errw); code != 0 {
		t.Fatalf("serve exit %d: %s", code, errw.String())
	}
	var lines []serveLine
	for dec := json.NewDecoder(&out); dec.More(); {
		var line serveLine
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if len(lines) != len(requests) {
		t.Fatalf("%d answers to %d requests", len(lines), len(requests))
	}
	return lines
}

func overlayRequest(tree string, changes map[string]any) map[string]any {
	params := map[string]any{"tree": tree}
	for k, v := range changes {
		params[k] = v
	}
	return map[string]any{"method": "overlay", "params": params}
}

// Every verb's answer over an overlay equals its answer over the same tree written to a fresh directory. A method
// serve adds later must have arguments here or be listed as refused.
func TestOverlayAnswersEqualMaterializedTree(t *testing.T) {
	root, base := serveTree(t)
	calls := map[string][][]string{
		"at": {
			{"main.go:6", "pkg/a.go:4", "pkg/b.go:3", "app.py:3", "data.bogus:1", "pkg:1", "app.py/x:1", "missing.go:1"},
			{"-in-process", "pkg/a.go:4", "app.py:3"},
		},
		"find": {{"*"}, {"B"}},
		"outline": {
			{"app.py", "main.go", "pkg/a.go", "pkg/b.go", "pkg", "data.bogus"},
			{"-skeleton", "pkg/b.go"},
			{"-format", "json", "pkg/b.go", "link.go"},
			{"-in-process", "pkg/b.go", "app.py"},
		},
		"window": {
			{"-size", "2", "app.py:3", "pkg/a.go:99", "pkg/b.go:3", "pkg:1", "data.bogus:1"},
			{"-in-process", "pkg/b.go:3"},
		},
	}
	refusedOverOverlay := []string{"boundaries", "closure", "deps", "extract", "mentions"}

	described := serveSession(t, root, map[string]any{"method": "describe"})[0]
	for _, m := range described.Result.Methods {
		if m != "describe" && m != "overlay" && calls[m] == nil && !slices.Contains(refusedOverOverlay, m) {
			t.Errorf("method %s neither answers over an overlay nor is listed as refused", m)
		}
	}

	added := "package pkg\n\n// B does nothing.\nfunc B() {}\n"
	for name, changes := range map[string]map[string]any{
		"files and deletions": {
			"files":  map[string][]byte{"pkg/b.go": []byte(added), "app.py": []byte("def top():\n    pass\n\ndef two():\n    pass"), "data.bogus": {}},
			"delete": []string{"broken.go"},
		},
		"second overlay": {
			"files":  map[string][]byte{"pkg/b.go": []byte(added)},
			"delete": []string{"broken.go"},
		},
		"a directory emptied and replaced by a file": {
			"files":  map[string][]byte{"pkg": []byte("x\n"), "app.py/x": []byte("y\n")},
			"delete": []string{"pkg/a.go", "app.py"},
		},
		"unified diff": {
			"diff": "--- a/pkg/a.go\n+++ b/pkg/a.go\n@@ -3,2 +3,2 @@\n // A does nothing.\n-func A() {}\n+func B() {}\n" +
				"diff --git a/pkg/b.go b/pkg/b.go\nnew file mode 100755\n--- /dev/null\n+++ b/pkg/b.go\n@@ -0,0 +1 @@\n+package pkg\n" +
				"diff --git a/link.go b/link.go\nnew file mode 120000\n--- /dev/null\n+++ b/link.go\n@@ -0,0 +1 @@\n+pkg/a.go\n\\ No newline at end of file\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			parent, source := base, root
			var requests []map[string]any
			if name == "second overlay" {
				first := map[string]any{"files": map[string][]byte{
					"pkg/b.go": []byte("package pkg\nfunc Interim() {}\n"),
					"app.py":   []byte("def inherited():\n    pass\n"),
				}}
				source = materializeOverlay(t, root, first)
				var err error
				parent, err = lang.DigestTree(os.DirFS(source))
				if err != nil {
					t.Fatal(err)
				}
				requests = append(requests, overlayRequest(base, first))
			}
			requests = append(requests, overlayRequest(parent, changes))
			n := len(requests)
			digest := serveSession(t, root, requests...)[n-1]
			if digest.Result == nil {
				t.Fatalf("overlay refused: %+v", digest.Error)
			}
			tree := digest.Result.Tree
			dir := materializeOverlay(t, source, changes)
			if got, err := lang.DigestTree(os.DirFS(dir)); err != nil || got != tree || tree == base {
				t.Fatalf("overlay digest %s, materialized %s %v, base %s", tree, got, err, base)
			}
			var labels [][]string
			for method, argSets := range calls {
				for _, args := range argSets {
					labels = append(labels, append([]string{method}, args...))
					requests = append(requests, map[string]any{"method": method, "params": map[string]any{"tree": tree, "args": args}})
				}
			}
			for _, method := range refusedOverOverlay {
				requests = append(requests, map[string]any{"method": method, "params": map[string]any{"tree": tree, "args": []string{"main.go"}}})
			}
			answers := serveSession(t, root, requests...)[n:]
			for i, c := range labels {
				var want, errw bytes.Buffer
				code := run(t.Context(), append([]string{c[0], "-root", dir}, c[1:]...), strings.NewReader(""), &want, &errw)
				got := answers[i]
				// An error text names the directory it read, the one thing that differs.
				wanted := strings.ReplaceAll(want.String(), dir, root)
				switch {
				case got.Result == nil && got.Error.Data.Reason == "outside_tree":
					// serve refuses a path under a file before the verb runs, over any tree.
					if !slices.Contains(c, "app.py/x:1") {
						t.Errorf("%v: refused", c)
					}
				case got.Result == nil:
					t.Errorf("%v: %+v", c, got.Error)
				case got.Result.Output != wanted || got.Result.Exit != code || got.Result.Tree != tree:
					t.Errorf("%v: exit %d output %s\nwant exit %d output %s", c, got.Result.Exit, got.Result.Output, code, wanted)
				}
			}
			for i, got := range answers[len(labels):] {
				if got.Error == nil || got.Error.Data.Reason != "overlay-unsupported" {
					t.Errorf("%s over an overlay: %+v", refusedOverOverlay[i], got)
				}
			}
		})
	}
	if now, err := lang.DigestTree(os.DirFS(root)); err != nil || now != base {
		t.Errorf("an overlay changed the served directory: %v", err)
	}
}

// materializeOverlay copies root to a fresh directory and makes changes there, the diff case by hand.
func materializeOverlay(t *testing.T, root string, changes map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.CopyFS(dir, os.DirFS(root)))
	write := func(name, text string, mode fs.FileMode) {
		path := filepath.Join(dir, name)
		must(os.MkdirAll(filepath.Dir(path), 0o755))
		must(os.WriteFile(path, []byte(text), mode))
	}
	deletions, _ := changes["delete"].([]string)
	for _, name := range deletions {
		must(os.Remove(filepath.Join(dir, name)))
		if parent := filepath.Dir(filepath.Join(dir, name)); parent != dir {
			_ = os.Remove(parent) // fails unless the deletion emptied it
		}
	}
	files, _ := changes["files"].(map[string][]byte)
	for name, data := range files {
		write(name, string(data), 0o644)
	}
	if changes["diff"] != nil {
		write("pkg/a.go", "package pkg\n\n// A does nothing.\nfunc B() {}\n", 0o644)
		write("pkg/b.go", "package pkg\n", 0o755)
		must(os.Symlink("pkg/a.go", filepath.Join(dir, "link.go")))
	}
	return dir
}

// A change that does not apply is refused with a typed reason, and so is a tree the session never made.
func TestOverlayRefusals(t *testing.T) {
	root, base := serveTree(t)
	for reason, changes := range map[string]map[string]any{
		"context-mismatch": {"diff": "--- a/pkg/a.go\n+++ b/pkg/a.go\n@@ -4 +4 @@\n-func Z() {}\n+func B() {}\n"},
		"malformed":        {"diff": "nothing", "delete": []string{"app.py"}},
		"missing":          {"delete": []string{"none.go"}},
		"outside-root":     {"files": map[string][]byte{"../x.go": []byte("x")}},
		"named-twice":      {"files": map[string][]byte{"app.py": []byte("x")}, "delete": []string{"app.py"}},
		"exists":           {"files": map[string][]byte{"pkg": []byte("x")}},
		"unsupported":      {"delete": []string{"pkg"}},
	} {
		got := serveSession(t, root, overlayRequest(base, changes))[0]
		if got.Error == nil || got.Error.Data.Reason != reason {
			t.Errorf("%s: got %+v %+v", reason, got.Result, got.Error)
		}
	}
	got := serveSession(t, root, overlayRequest("0", nil))[0]
	if got.Error == nil || got.Error.Data.Reason != "unknown_tree" {
		t.Errorf("unknown base: %+v", got)
	}
}

func TestOverlayKilledChildReportsOnlyPath(t *testing.T) {
	root, base := serveTree(t)
	const marker = "source-bytes-must-stay-private"
	changes := map[string]any{"files": map[string][]byte{"fault-kill.txt": []byte(marker)}}
	dir := materializeOverlay(t, root, changes)
	tree, err := lang.DigestTree(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	got := serveSession(t, root, overlayRequest(base, changes), map[string]any{
		"method": "window", "params": map[string]any{"tree": tree, "args": []string{"fault-kill.txt:1"}},
	})[1]
	if got.Result == nil {
		t.Fatalf("window refused: %+v", got.Error)
	}
	out := got.Result.Output
	if !strings.Contains(out, "fault-kill.txt") || !strings.Contains(out, "killed") ||
		strings.Contains(out, marker) || strings.Contains(out, base64.StdEncoding.EncodeToString([]byte(marker))) {
		t.Errorf("wanted a killed read naming only the path, got %q", out)
	}
}

func TestOverlaySessionLimitPreservesTrees(t *testing.T) {
	root, base := serveTree(t)
	change := func(i int) map[string]any {
		return map[string]any{"files": map[string][]byte{"app.py": []byte(fmt.Sprintf("def v%d(): pass\n", i))}}
	}
	dir := materializeOverlay(t, root, change(0))
	first, err := lang.DigestTree(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	var requests []map[string]any
	for i := range 65 {
		requests = append(requests, overlayRequest(base, change(i)))
	}
	requests = append(requests, overlayRequest(base, change(0)), overlayRequest(first, nil),
		map[string]any{"method": "outline", "params": map[string]any{"tree": first, "args": []string{"-in-process", "app.py"}}})
	got := serveSession(t, root, requests...)
	for i, line := range got[:64] {
		if line.Result == nil {
			t.Fatalf("overlay %d: %+v", i, line.Error)
		}
	}
	if refusal := got[64].Error; refusal == nil || refusal.Code != -32001 || refusal.Data.Reason != "overlay-limit" {
		t.Errorf("65th distinct overlay: %+v", refusal)
	}
	for i, line := range got[65:] {
		if line.Result == nil || line.Result.Tree != first || (i == 2 && !strings.Contains(line.Result.Output, "v0")) {
			t.Errorf("reusing the first overlay after refusal, request %d: %+v %+v", i, line.Result, line.Error)
		}
	}
}
