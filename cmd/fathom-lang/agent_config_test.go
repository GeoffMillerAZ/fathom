package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentConfig(t *testing.T) {
	root := t.TempDir()
	write := func(body string) (string, int) {
		if err := os.WriteFile(filepath.Join(root, ".mcp.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		out, _, code := runCmd(t, "agent-config", "-root", root)
		if err := validateRows(validator(t, "agent-config"), out); err != nil {
			t.Error(err)
		}
		if again, _, _ := runCmd(t, "agent-config", "-root", root); again != out {
			t.Error("a rerun differs")
		}
		return out, code
	}
	out, code := write(`{"mcpServers":{"a":{"command":"npx","args":["pkg"]}}}`)
	if code != 0 || !strings.Contains(out, `"class":"floating"`) || strings.Contains(out, `"pkg"`) {
		t.Errorf("exit %d: %s", code, out)
	}
	if out, code := write(`{`); code != 1 || !strings.Contains(out, `"reason":"syntax-error"`) || strings.Contains(out, `"servers"`) {
		t.Errorf("a broken file, exit %d: %s", code, out)
	}
	if out, code := write(`{}`); code != 0 || !strings.Contains(out, `"servers":[]`) {
		t.Errorf("no server, exit %d: %s", code, out)
	}
	if _, _, code := runCmd(t, "agent-config", "x"); code != 2 {
		t.Errorf("an argument: exit %d", code)
	}
}

func TestAgentConfigInstructionPaths(t *testing.T) {
	root := t.TempDir()
	body := "[a](AGENTS.md)\n`gone-name.md/`\n"
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code := runCmd(t, "agent-config", "-root", root)
	if err := validateRows(validator(t, "agent-config"), out); err != nil {
		t.Error(err)
	}
	if code != 0 || !strings.Contains(out, `"path":"AGENTS.md"`) || !strings.Contains(out, `{"line":2,"form":"code","status":"missing"}`) || strings.Contains(out, "gone-name") {
		t.Errorf("exit %d: %s", code, out)
	}
}
