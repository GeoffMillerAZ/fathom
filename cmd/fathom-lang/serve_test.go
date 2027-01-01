package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type serveLine struct {
	Result *struct {
		Exit    int             `json:"exit"`
		Error   string          `json:"error"`
		Output  string          `json:"output"`
		Tree    string          `json:"tree"`
		Tools   json.RawMessage `json:"tools"`
		Methods []string        `json:"methods"`
	} `json:"result"`
	Error *struct {
		Code int `json:"code"`
		Data struct {
			Reason string `json:"reason"`
		} `json:"data"`
	} `json:"error"`
}

func serveOnce(t *testing.T, root, method, tree string, args ...string) (serveLine, string) {
	t.Helper()
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": map[string]any{"tree": tree, "args": args}})
	if err != nil {
		t.Fatal(err)
	}
	var out, errw bytes.Buffer
	if code := run(t.Context(), []string{"serve", "-root", root}, bytes.NewReader(append(req, '\n')), &out, &errw); code != 0 {
		t.Fatalf("serve exit %d: %s", code, errw.String())
	}
	var line serveLine
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON line: %v: %s", err, out.String())
	}
	return line, out.String()
}

func serveTree(t *testing.T) (root, digest string) {
	t.Helper()
	root = t.TempDir()
	for name, text := range map[string]string{
		"go.mod":     "module example.com/m\n\ngo 1.22\n",
		"main.go":    "package main\n\nimport \"example.com/m/pkg\"\n\nfunc main() {\n\tpkg.A()\n}\n",
		"pkg/a.go":   "package pkg\n\n// A does nothing.\nfunc A() {}\n",
		"app.py":     "class Greeter:\n    def hello(self):\n        return 1\n",
		"broken.go":  "package main\n\nfunc (\n",
		"data.bogus": "x\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	digest, err := lang.DigestTree(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	return root, digest
}

func TestServeAnswersEqualTheOneShotVerbs(t *testing.T) {
	root, digest := serveTree(t)
	for _, c := range [][]string{
		{"at", "main.go:6", "pkg/a.go:4", "app.py:3", "broken.go:3", "missing.go:1"},
		{"find", "A"},
		{"find", "-max", "0", "*"},
		{"outline", "app.py", "main.go"},
		{"outline", "-format", "json", "pkg/a.go", "data.bogus"},
		{"window", "-size", "2", "app.py:3", "pkg/a.go:99"},
		{"closure", "main.go"},
		{"closure", "-reverse", "-format", "dot", "pkg/a.go"},
	} {
		var want, errw bytes.Buffer
		args := append([]string{c[0], "-root", root}, c[1:]...)
		code := run(t.Context(), args, strings.NewReader(""), &want, &errw)
		got, raw := serveOnce(t, root, c[0], digest, c[1:]...)
		if got.Result == nil {
			t.Errorf("%v: no result: %s", c, raw)
			continue
		}
		if got.Result.Output != want.String() || got.Result.Exit != code || got.Result.Tree != digest {
			t.Errorf("%v: exit %d output %q, want exit %d output %q", c, got.Result.Exit, got.Result.Output, code, want.String())
		}
		if _, again := serveOnce(t, root, c[0], digest, c[1:]...); again != raw {
			t.Errorf("%v: rerun differs", c)
		}
	}
}

func TestServeRefusals(t *testing.T) {
	root, digest := serveTree(t)
	outside := filepath.Join(t.TempDir(), "o.go")
	if err := os.WriteFile(outside, []byte("package o\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	stale, _ := serveOnce(t, root, "at", digest, "main.go:6")
	if stale.Error == nil || stale.Error.Code != -32001 || stale.Error.Data.Reason != "unknown_tree" {
		t.Fatalf("a stale digest must be refused: %+v", stale)
	}
	digest, err := lang.DigestTree(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, reason string
		args           []string
	}{
		{"at", "outside_tree", []string{"../x.go:1"}},
		{"at", "outside_tree", []string{outside + ":1"}},
		{"outline", "outside_tree", []string{"link.go"}},
		{"window", "outside_tree", []string{"link.go:1"}},
		{"closure", "outside_tree", []string{"--", "../x.go"}},
		{"find", "flag_not_served", []string{"--root=/", "A"}},
		{"window", "flag_not_served", []string{"-supervised-child"}},
		{"at", "usage", []string{"main.go"}},
	} {
		got, raw := serveOnce(t, root, c.method, digest, c.args...)
		if got.Error == nil || got.Error.Code != -32602 || got.Error.Data.Reason != c.reason {
			t.Errorf("%s %v: want %s, got %s", c.method, c.args, c.reason, raw)
		}
	}
}

func TestServeDescribeReturnsTheToolTable(t *testing.T) {
	source, err := os.ReadFile("../../examples/lang/agenttools/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(agentTools, source) {
		t.Fatal("agenttools.json differs from examples/lang/agenttools/tools.json: copy it over")
	}
	root, digest := serveTree(t)
	got, raw := serveOnce(t, root, "describe", "")
	var want bytes.Buffer
	if err := json.Compact(&want, source); err != nil {
		t.Fatal(err)
	}
	if got.Result == nil || got.Result.Tree != digest || string(got.Result.Tools) != want.String() {
		t.Fatalf("describe: %s", raw)
	}
}

// A failed verb is named by a typed reason: its error text may name the served root.
func TestServeFailedVerbNamesNoLocalPath(t *testing.T) {
	root, digest := serveTree(t)
	got, raw := serveOnce(t, root, "closure", digest, "missing.go")
	if got.Result == nil || got.Result.Exit != 1 || !strings.Contains(raw, `"error":"verb_failed"`) {
		t.Fatalf("want exit 1 with a typed reason: %s", raw)
	}
	// The parent holds the test's name. The root's own name is a few digits, which a digest can hold by chance.
	if strings.Contains(raw, filepath.Base(filepath.Dir(root))) {
		t.Fatalf("the response names the root: %s", raw)
	}
}
