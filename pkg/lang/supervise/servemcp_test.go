package supervise_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

type mcpLine struct {
	Result *struct {
		ProtocolVersion string `json:"protocolVersion"`
		Tools           []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
		Content []struct {
			Type string `json:"type"`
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

func mcpSession(t *testing.T, o supervise.ServeOptions, requests ...string) []mcpLine {
	t.Helper()
	var out bytes.Buffer
	if err := supervise.ServeMCP(context.Background(), strings.NewReader(strings.Join(requests, "\n")+"\n"), &out, o); err != nil {
		t.Fatal(err)
	}
	var lines []mcpLine
	dec := json.NewDecoder(&out)
	for dec.More() {
		var l mcpLine
		if err := dec.Decode(&l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	return lines
}

func mcpOptions(tools []byte) supervise.ServeOptions {
	return supervise.ServeOptions{
		Tree:  fstest.MapFS{"a.go": {Data: []byte("package a\n")}},
		Tools: tools,
		Methods: map[string]supervise.ServeMethod{
			"outline": func(_ context.Context, args []string) (supervise.ServeAnswer, error) {
				if args[len(args)-1] == "bad" {
					return supervise.ServeAnswer{Exit: 1, Error: "verb_failed"}, nil
				}
				return supervise.ServeAnswer{Output: []byte(strings.Join(args, " "))}, nil
			},
		},
	}
}

func TestServeMCPToolListMatchesTheTable(t *testing.T) {
	source, err := os.ReadFile("../../../examples/lang/agenttools/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"input_schema"`
			Command     []string        `json:"command"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(source, &table); err != nil {
		t.Fatal(err)
	}
	served := slices.DeleteFunc(slices.Clone(table.Tools), func(t struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		InputSchema json.RawMessage `json:"input_schema"`
		Command     []string        `json:"command"`
	}) bool {
		return t.Command[0] != "fathom-lang" || t.Command[1] != "outline"
	})
	table.Tools = served
	got := mcpSession(t, mcpOptions(source), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if len(got) != 1 || got[0].Result == nil || len(table.Tools) == 0 || len(got[0].Result.Tools) != len(table.Tools) {
		t.Fatalf("tools/list and the table differ in length: %+v", got)
	}
	compact := func(raw json.RawMessage) string {
		var b bytes.Buffer
		if err := json.Compact(&b, raw); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	for i, want := range table.Tools {
		have := got[0].Result.Tools[i]
		if have.Name != want.Name || have.Description != want.Description || compact(have.InputSchema) != compact(want.InputSchema) {
			t.Errorf("tool %d differs: %s, want %s", i, have.Name, want.Name)
		}
	}
}

func TestServeMCPProtocol(t *testing.T) {
	table := []byte(`{"tools":[
		{"name":"one","input_schema":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]},"command":["fathom-lang","outline","--","{path}"]},
		{"name":"many","input_schema":{"type":"object","properties":{"paths":{"type":"array"}},"required":["paths"]},"command":["fathom-lang","outline","--","{paths}"]},
		{"name":"shell","input_schema":{"type":"object"},"command":["sh","-c","true"]},
		{"name":"other","input_schema":{"type":"object"},"command":["fathom-lang","deps"]}]}`)
	call := func(name, args string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
	}
	got := mcpSession(t, mcpOptions(table),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
		call("one", `{"path":"a.go"}`),
		call("many", `{"paths":["a.go","b.go"]}`),
		call("one", `{"path":"bad"}`),
		call("shell", `{}`),
		call("other", `{}`),
		call("one", `{}`),
		call("one", `{"path":1}`),
		call("many", `{"paths":[]}`),
		call("one", `{"path":"a.go","extra":"x"}`),
		call("none", `{}`),
		`{"jsonrpc":"2.0","id":4,"method":"outline"}`,
	)
	if len(got) != 14 {
		t.Fatalf("%d responses", len(got))
	}
	if got[0].Result.ProtocolVersion != "2024-11-05" || got[1].Result.ProtocolVersion != "2025-06-18" || got[2].Result == nil {
		t.Errorf("initialize and ping: %+v", got[:3])
	}
	for i, want := range map[int]struct {
		text    string
		isError bool
	}{3: {"-- a.go", false}, 4: {"-- a.go b.go", false}, 5: {"verb_failed", true}, 6: {"tool_not_served", true}, 7: {"tool_not_served", true}} {
		r := got[i].Result
		if r == nil || len(r.Content) == 0 || r.Content[len(r.Content)-1].Text != want.text || r.IsError != want.isError {
			t.Errorf("response %d: %+v", i, got[i])
		}
	}
	for i, want := range map[int]string{8: "path", 9: "path", 10: "paths", 11: "extra"} {
		if got[i].Error == nil || got[i].Error.Data.Argument != want {
			t.Errorf("response %d: want argument %s, got %+v", i, want, got[i].Error)
		}
	}
	for i := 8; i < 13; i++ {
		if got[i].Error == nil || got[i].Error.Code != -32602 {
			t.Errorf("response %d: want invalid params, got %+v", i, got[i])
		}
	}
	if got[13].Error == nil || got[13].Error.Code != -32601 {
		t.Errorf("a serve method is not an MCP method: %+v", got[13])
	}
}

// The MCP mode lives in this package only. No package the door imports reaches it, and it links no MCP server
// of fathom's, no HTTP and no socket package.
func TestServeMCPClosure(t *testing.T) {
	const module = "github.com/geoffmilleraz/fathom/"
	deps := func(pkg string) []string {
		cmd := exec.Command("go", "list", "-deps", pkg)
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list -deps %s: %v", pkg, err)
		}
		return strings.Fields(string(out))
	}
	for _, door := range []string{"..", "../view", "../coverage"} {
		for _, p := range deps(door) {
			if p == module+"pkg/lang/supervise" {
				t.Errorf("%s reaches the MCP mode", door)
			}
		}
	}
	own := deps(".")
	if len(own) < 10 {
		t.Fatalf("only %d dependencies listed", len(own))
	}
	for _, p := range own {
		if p == "net/http" || strings.HasPrefix(p, module+"internal/mcp") {
			t.Errorf("pkg/lang/supervise reaches %s", p)
		}
	}
	// The door's wasm runtime links net, so the socket rule is held on this package's own imports.
	cmd := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", ".")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list .: %v", err)
	}
	for _, imp := range strings.Fields(string(out)) {
		if imp == "net" || strings.HasPrefix(imp, "net/") || imp == "syscall" {
			t.Errorf("pkg/lang/supervise imports %s", imp)
		}
	}
}

func TestServeMCPInitializeWithoutParams(t *testing.T) {
	got := mcpSession(t, mcpOptions([]byte(`{"tools":[]}`)),
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"initialize","params":42}`)
	if len(got) != 3 || got[0].Result == nil || got[1].Result == nil ||
		got[0].Result.ProtocolVersion == "" || got[0].Result.ProtocolVersion != got[1].Result.ProtocolVersion ||
		got[2].Error == nil || got[2].Error.Data.Reason != "malformed" {
		t.Fatalf("initialize with omitted, empty and invalid params: %+v", got)
	}
}
