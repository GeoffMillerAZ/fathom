package view_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// brief is one server as one line, without its position.
func brief(s view.MCPServer) string {
	out := s.Transport
	if s.TransportUnknown != "" {
		out += "(" + s.TransportUnknown + ")"
	}
	if st := s.Start; st != nil {
		for _, part := range []string{st.Kind, st.Runner, st.Class, st.File, st.Unknown} {
			if part != "" {
				out += " " + part
			}
		}
	}
	for _, e := range s.Env {
		out += " env:" + e.Name + "=" + e.Form
	}
	for _, e := range s.Headers {
		out += " header:" + e.Name + "=" + e.Form
	}
	return out
}

func TestReadMCPServers(t *testing.T) {
	files := view.ReadMCPServers(os.DirFS("testdata/agentconfig"))
	got := map[string]string{}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path+" "+f.Status+" "+f.Reason)
		if f.Status != "read" && f.Servers != nil {
			t.Errorf("%s: an unread file lists servers", f.Path)
		}
		for _, s := range f.Servers {
			got[s.Name] = brief(s)
			if s.Line < 1 {
				t.Errorf("%s has no line", s.Name)
			}
		}
	}
	if want := ".codex/config.toml read ,.cursor/mcp.json unknown syntax-error,.mcp.json read ,.vscode/mcp.json read "; strings.Join(paths, ",") != want {
		t.Errorf("files %q", paths)
	}
	for name, want := range map[string]string{
		"exact-npx": "process package npx exact", "bare-npx": "process package npx floating",
		"latest-npx": "process package npx floating", "range-npx": "process package npx floating",
		"partial-npx": "process package npx floating", "tag-npx": "process package npx floating",
		"dash-p": "process package npx floating", "package-eq": "process package npx exact",
		"git-npx": "process package npx floating", "git-sha": "process package npx exact",
		"tarball": "process package npx unknown url", "alias": "process package npx exact",
		"referenced": "process package npx unknown reference", "odd-flag": "process unknown npx unknown-flag",
		"bunx": "process package bunx exact", "pnpm": "process package pnpm floating", "yarn": "process package yarn exact",
		"pnpm-exec": "process program", "four-part": "process package npx floating", "trailing-dot": "process package npx floating",
		"pnpm-package": "process package pnpm exact", "pnpm-spaced": "process package pnpm exact", "pnpm-dir": "process unknown pnpm unknown-flag", "uvx-at": "process package uvx exact", "uvx-latest": "process package uvx floating",
		"uvx-from": "process package uvx exact", "uvx-range": "process package uvx floating",
		"uvx-git": "process package uvx floating", "uvx-placeholder": "process package uvx unknown not-a-package", "pipx": "process package pipx exact",
		"docker-digest": "process container docker exact", "docker-tag": "process container docker floating",
		"podman": "process container podman floating", "docker-bad": "process container docker unknown not-a-reference",
		"compose": "process program", "line": "process unknown command-is-a-line", "shell": "process program",
		"present": "process file present", "missing": "process file missing", "outside": "process file unknown outside-the-tree",
		"module": "process program", "plain": "process program",
		"remote": "remote header:Authorization=reference header:X-Team=literal",
		"both":   "unknown(command-and-url)", "neither": "unknown(no-command-or-url)",
		"envs": "process program env:DEBUG=literal env:GITHUB_TOKEN=reference env:MODE=literal",
		"v":    "process file present env:KEY=reference", "w": "remote",
		"one":   "process package uvx exact env:A=literal env:HOME_TOKEN=reference",
		"two.x": "remote header:Authorization=reference header:X-A=literal header:X-B=reference",
	} {
		if got[name] != want {
			t.Errorf("%s: got %q, want %q", name, got[name], want)
		}
	}
}

func TestReadMCPServersGapsAndNames(t *testing.T) {
	token := "gh" + "p_" + strings.Repeat("aB3d", 9)
	for body, want := range map[string]string{
		`{"mcpServers":{"a":{},"a":{}}}`: "unknown duplicate-key",
		`{"mcpServers":[]}`:              "unknown bad-shape",
		`{"mcpServers":{}} x`:            "unknown syntax-error",
		``:                               "unknown syntax-error",
		strings.Repeat(" ", 1<<20+1):     "unknown too-large",
		`{}`:                             "read ",
	} {
		files := view.ReadMCPServers(fstest.MapFS{".mcp.json": {Data: []byte(body)}})
		if len(files) != 1 || files[0].Status+" "+files[0].Reason != want {
			t.Errorf("%.40q: %+v, want %q", body, files, want)
		}
	}
	body := fmt.Sprintf(`{"mcpServers":{%q:{"command":"x","env":{%q:"1"}}}}`, token, token)
	out, err := json.Marshal(view.ReadMCPServers(fstest.MapFS{".mcp.json": {Data: []byte(body)}}))
	if err != nil || bytes.Contains(out, []byte(token)) || !bytes.Contains(out, []byte(`"name_withheld":true`)) {
		t.Errorf("a credential-shaped name: %s %v", out, err)
	}
	if got := view.ReadMCPServers(fstest.MapFS{}); got == nil || len(got) != 0 {
		t.Errorf("no file: %#v", got)
	}
}

func TestReadMCPServersWithheldNamesKeepOneOrder(t *testing.T) {
	a, b := "gh"+"p_"+strings.Repeat("aB3d", 9), "gh"+"p_"+strings.Repeat("eF5g", 9)
	fsys := fstest.MapFS{".mcp.json": {Data: []byte(fmt.Sprintf(`{"mcpServers":{%q:{"command":"x"},%q:{"url":"u"}}}`, a, b))}}
	for range 50 {
		servers := view.ReadMCPServers(fsys)[0].Servers
		if len(servers) != 2 || servers[0].Transport != "process" || servers[1].Transport != "remote" {
			t.Fatalf("two withheld names on one line changed order: %+v", servers)
		}
	}
}

// The record holds what the native parsers answer on the hand-written tree
// (calibration/oracles/lang-library/lp2-75a/oracle.py -record). The reader must give the same servers both ways.
func TestMCPServersAgreeWithNativeParsers(t *testing.T) {
	src, err := os.ReadFile("testdata/agentconfig-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct{ Servers []string }
	if err := json.Unmarshal(src, &record); err != nil {
		t.Fatal(err)
	}
	native := map[string]bool{}
	for _, s := range record.Servers {
		native[s] = true
	}
	for _, f := range view.ReadMCPServers(os.DirFS("testdata/agentconfig")) {
		for _, s := range f.Servers {
			// The native parsers give no reason for an unknown start.
			if s.Start != nil {
				s.Start.Unknown = ""
			}
			line := fmt.Sprintf("%s:%d %s %s", f.Path, s.Line, s.Name, brief(s))
			if !native[line] {
				t.Errorf("ours only: %s", line)
			}
			delete(native, line)
		}
	}
	for line := range native {
		t.Errorf("native only: %s", line)
	}
}

// npm exec, bun x and cmd /c start the same package a bare runner does.
func TestReadMCPServersUnwrapsRunners(t *testing.T) {
	body := `{"mcpServers":{
"exec":{"command":"npm","args":["exec","-y","pkg"]},
"x":{"command":"npm","args":["--silent","x","--","pkg@1.2.3"]},
"run":{"command":"npm","args":["run","start"]},
"bunx":{"command":"bun","args":["x","pkg@1.2.3"]},
"late":{"command":"npm","args":["exec","tool@1.2.3","--package=pkg"]},
"tail":{"command":"npm","args":["exec","pkg@1.2.3","--","--package=other","--x"]},
"after":{"command":"npm","args":["exec","pkg@1.2.3","--port","80"]},
"parseable":{"command":"npm","args":["exec","-p","pkg@1.2.3"]},
"cmd":{"command":"cmd","args":["/c","npx","-y","pkg@latest"]},
"cmdexe":{"command":"cmd.exe","args":["/C","uvx","pkg==1.0.0"]},
"cmdline":{"command":"cmd","args":["/c","npx -y pkg"]},
"other":{"command":"cmd","args":["/k","npx","pkg"]}}}`
	got := map[string]string{}
	for _, f := range view.ReadMCPServers(fstest.MapFS{".mcp.json": {Data: []byte(body)}}) {
		for _, s := range f.Servers {
			got[s.Name] = brief(s)
		}
	}
	for name, want := range map[string]string{
		"exec": "process package npm floating", "x": "process package npm exact", "run": "process program",
		"bunx": "process package bunx exact", "late": "process package npm floating", "tail": "process package npm exact",
		"after": "process package npm exact", "parseable": "process package npm exact", "cmd": "process package npx floating",
		"cmdexe": "process package uvx exact", "cmdline": "process unknown command-is-a-line", "other": "process program",
	} {
		if got[name] != want {
			t.Errorf("%s: got %q, want %q", name, got[name], want)
		}
	}
}
