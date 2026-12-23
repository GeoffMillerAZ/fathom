package main

import (
	"bytes"
	"encoding/json"
	"testing"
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
		if again := mcp(); again != raw {
			t.Errorf("%v: rerun differs", c.args)
		}
	}
}
