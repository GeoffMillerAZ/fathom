package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDepsNodeRuntimeArcsMeetBoundaryRules(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{
		"main.js": "require('child_process');",
		"main.ts": "import 'node:child_process';",
		"top.js":  "require('./main.js');",
		"rules.json": `{"schema_version":2,"rules":[
			{"id":"direct-js","from":["main.js"],"deny":["node:child_process"],"reason":"No processes."},
			{"id":"direct-ts","from":["main.ts"],"deny":["node:child_process"],"reason":"No processes."},
			{"id":"reached","from":["top.js"],"deny_reachable":["node:child_process"],"reason":"No processes."}
		]}`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, errw, _ := runBoundariesTest(t, []string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json")})
	if got := strings.Count(out, `"verdict": "violated"`); got != 3 {
		t.Fatalf("violated rules: %d\n%s%s", got, out, errw)
	}
}
