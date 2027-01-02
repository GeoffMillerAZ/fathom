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

// Each tool the session serves answers over MCP with the output and exit of the serve method it maps onto.
func TestServeMCPAnswersEqualServe(t *testing.T) {
	root, digest := serveTree(t)
	for _, c := range []struct {
		tool, method string
		input        map[string]any
		args         []string
	}{
		{"outline_file", "outline", map[string]any{"path": "app.py"}, []string{"--", "app.py"}},
		{"outline_file", "outline", map[string]any{"path": "main.go"}, []string{"--", "main.go"}},
		{"outline_file", "outline", map[string]any{"path": "data.bogus"}, []string{"--", "data.bogus"}},
		{"enclosing_symbol", "at", map[string]any{"locations": []string{"main.go:6", "pkg/a.go:4", "app.py:3", "broken.go:3", "missing.go:1"}},
			[]string{"--", "main.go:6", "pkg/a.go:4", "app.py:3", "broken.go:3", "missing.go:1"}},
		{"boundary_check", "boundaries", map[string]any{"rules": "missing.json", "paths": []string{"app.py"}}, []string{"--rules", "missing.json", "--", "app.py"}},
		{"outline_file", "outline", map[string]any{"path": "../x.go"}, []string{"--", "../x.go"}},
	} {
		req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": c.tool, "arguments": c.input}})
		if err != nil {
			t.Fatal(err)
		}
		mcp := func() string {
			var out, errw bytes.Buffer
			if code := run(t.Context(), []string{"serve", "-mcp", "-root", root}, bytes.NewReader(append(req, '\n')), &out, &errw); code != 0 {
				t.Fatalf("serve -mcp exit %d: %s", code, errw.String())
			}
			return out.String()
		}
		raw := mcp()
		var got struct {
			Result *struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
			Error *struct {
				Code int `json:"code"`
				Data struct {
					Reason string `json:"reason"`
				} `json:"data"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatalf("not one JSON line: %v: %s", err, raw)
		}
		want, wantRaw := serveOnce(t, root, c.method, digest, c.args...)
		switch {
		case want.Error != nil:
			if got.Error == nil || got.Error.Code != want.Error.Code || got.Error.Data.Reason != want.Error.Data.Reason {
				t.Errorf("%v: %s, want %s", c.args, raw, wantRaw)
			}
		case got.Result == nil || len(got.Result.Content) == 0:
			t.Errorf("%v: no result: %s", c.args, raw)
		case got.Result.Content[0].Text != want.Result.Output || got.Result.IsError != (want.Result.Exit != 0):
			t.Errorf("%v: %s, want %s", c.args, raw, wantRaw)
		}
		if c.tool == "boundary_check" && (want.Result == nil || want.Result.Error != verbFailed || got.Result == nil ||
			len(got.Result.Content) != 2 || got.Result.Content[1].Text != want.Result.Error) {
			t.Errorf("missing rules should yield the same typed failure: %s, want %s", raw, wantRaw)
		}
		if again := mcp(); again != raw {
			t.Errorf("%v: rerun differs", c.args)
		}
	}
}

// Every tool serve -mcp lists runs, and its text is the bytes of its command.
func TestServeMCPEveryListedToolRuns(t *testing.T) {
	root, _ := serveTree(t)
	for name, text := range map[string]string{
		"util.py":      "def add(a, b):\n    return a + b\n",
		"web/index.ts": "import { f } from './lib'\nf()\n",
		"web/lib.ts":   "export function f() {}\n",
		"README.md":    "Call `Greeter` first.\n",
		"rules.json":   `{"schema_version":1,"rules":[{"id":"r","from":["web/**"],"deny":["go:net/http/**"],"reason":"Offline."}]}`,
	} {
		writeServeFile(t, root, name, text)
	}
	t.Chdir(root)
	var table struct {
		Tools []struct {
			Name    string         `json:"name"`
			Command []string       `json:"command"`
			Example map[string]any `json:"example_input"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(agentTools, &table); err != nil {
		t.Fatal(err)
	}
	listed := serveMCPLine(t, root, "tools/list", nil)
	if listed.Result == nil || len(listed.Result.Tools) < 6 {
		t.Fatalf("tools/list: %+v", listed)
	}
	for _, tool := range listed.Result.Tools {
		for _, want := range table.Tools {
			if want.Name != tool.Name {
				continue
			}
			args := []string{want.Command[1], "-root", root}
			for _, element := range want.Command[2:] {
				name, ok := strings.CutPrefix(element, "{")
				if !ok {
					args = append(args, element)
					continue
				}
				switch v := want.Example[strings.TrimSuffix(name, "}")].(type) {
				case string:
					args = append(args, v)
				case []any:
					for _, one := range v {
						args = append(args, one.(string))
					}
				}
			}
			var out, errw bytes.Buffer
			code := run(t.Context(), args, strings.NewReader(""), &out, &errw)
			got := serveMCPLine(t, root, "tools/call", map[string]any{"name": tool.Name, "arguments": want.Example})
			if got.Result == nil || len(got.Result.Content) == 0 {
				t.Errorf("%s: no result: %+v", tool.Name, got.Error)
				continue
			}
			if text := got.Result.Content[0].Text; text == "tool_not_served" || text != out.String() || got.Result.IsError != (code != 0) {
				t.Errorf("%s: error %v text %q, want exit %d %q (%s)", tool.Name, got.Result.IsError, text, code, out.String(), errw.String())
			}
		}
	}
}

// The methods that read the directory refuse every path outside it, an overlay and every flag they do not name.
func TestServeNewMethodsAreConfined(t *testing.T) {
	root, _ := serveTree(t)
	outsideDir := t.TempDir()
	writeServeFile(t, outsideDir, "o.go", "package o\n")
	writeServeFile(t, outsideDir, "rules.json", "{}")
	for link, target := range map[string]string{"link.go": "o.go", "link.json": "rules.json", "linkdir": "."} {
		if err := os.Symlink(filepath.Join(outsideDir, target), filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	writeServeFile(t, root, "rules.json", "{}")
	digest, err := lang.DigestTree(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(outsideDir, "o.go")
	type refusal struct {
		method, reason string
		args           []string
	}
	cases := []refusal{}
	for _, bad := range []string{"../o.go", abs, "link.go", "linkdir/o.go"} {
		cases = append(cases,
			refusal{"deps", "outside_tree", []string{"--", bad}},
			refusal{"boundaries", "outside_tree", []string{"--rules", "rules.json", "--", bad}},
			refusal{"extract", "outside_tree", []string{"-walk", "-rows", "--", bad}},
			refusal{"mentions", "outside_tree", []string{"--", bad}},
			refusal{"boundaries", "outside_tree", []string{"--rules", bad}},
			refusal{"boundaries", "outside_tree", []string{"-rules=" + bad}},
			refusal{"deps", "outside_tree", []string{"-build-context", bad, "main.go"}},
		)
	}
	cases = append(cases, refusal{"boundaries", "outside_tree", []string{"--rules", "link.json"}})
	for method, flags := range map[string][]string{
		"deps":       {"-root=/", "-companion=x", "-tree"},
		"boundaries": {"-root=/"},
		"extract":    {"-root=/", "-supervised-child", "-siblings=-", "-cache=x", "-result-cache=x", "-pack=x", "-archive=x", "-validate-archive=x", "-out=x", "-git=x"},
		"mentions":   {"-root=/"},
	} {
		for _, f := range flags {
			cases = append(cases, refusal{method, "flag_not_served", []string{f}})
		}
	}
	// "--" taken as a flag's value does not end the flags.
	cases = append(cases, refusal{"deps", "flag_not_served", []string{"-dialect", "--", "-root=/", "main.go"}})
	for _, c := range cases {
		got, raw := serveOnce(t, root, c.method, digest, c.args...)
		if got.Error == nil || got.Error.Data.Reason != c.reason {
			t.Errorf("%s %v: want %s, got %s", c.method, c.args, c.reason, raw)
		}
	}
	for _, method := range []string{"deps", "boundaries", "extract", "mentions"} {
		var in bytes.Buffer
		for i, req := range []map[string]any{
			{"method": "overlay", "params": map[string]any{"tree": digest, "files": map[string][]byte{"new.go": []byte("package main\n")}}},
		} {
			req["jsonrpc"], req["id"] = "2.0", i
			if err := json.NewEncoder(&in).Encode(req); err != nil {
				t.Fatal(err)
			}
		}
		var out, errw bytes.Buffer
		if code := run(t.Context(), []string{"serve", "-root", root}, bytes.NewReader(in.Bytes()), &out, &errw); code != 0 {
			t.Fatalf("serve exit %d: %s", code, errw.String())
		}
		var over serveLine
		if err := json.Unmarshal(out.Bytes(), &over); err != nil || over.Result == nil {
			t.Fatalf("overlay: %s", out.String())
		}
		if err := json.NewEncoder(&in).Encode(map[string]any{"jsonrpc": "2.0", "id": 2, "method": method, "params": map[string]any{"tree": over.Result.Tree, "args": []string{}}}); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		run(t.Context(), []string{"serve", "-root", root}, &in, &out, &errw)
		if !strings.Contains(out.String(), `"reason":"overlay-unsupported"`) {
			t.Errorf("%s over an overlay: %s", method, out.String())
		}
	}
}

type serveMCPAnswer struct {
	Result *struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	} `json:"result"`
	Error *struct {
		Code int `json:"code"`
		Data struct {
			Reason   string `json:"reason"`
			Argument string `json:"argument"`
		} `json:"data"`
	} `json:"error"`
}

func serveMCPLine(t *testing.T, root, method string, params map[string]any) serveMCPAnswer {
	t.Helper()
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	var out, errw bytes.Buffer
	if code := run(t.Context(), []string{"serve", "-mcp", "-root", root}, bytes.NewReader(append(req, '\n')), &out, &errw); code != 0 {
		t.Fatalf("serve -mcp exit %d: %s", code, errw.String())
	}
	var got serveMCPAnswer
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("not one JSON line: %v: %s", err, out.String())
	}
	return got
}

func writeServeFile(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
