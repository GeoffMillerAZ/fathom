package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

func TestEmptyAnswerSaysWhy(t *testing.T) {
	py := writeTree(t, map[string]string{"a.py": "def f():\n    a.f()\n"})
	rust := writeTree(t, map[string]string{"a.rs": "fn f() {}\n"})
	ts := writeTree(t, map[string]string{"a.ts": "export const a = 1\n"})

	for flagName, value := range map[string]string{"-kind": "func", "-dialect": "py"} {
		out, stderr, code := runCmd(t, "find", "-root", py, flagName, value, "f")
		accepted := map[string]string{"-kind": "function", "-dialect": "python"}[flagName]
		if code != 2 || out != "" || !strings.Contains(stderr, accepted) {
			t.Errorf("find %s %s: exit %d: %s%s", flagName, value, code, out, stderr)
		}
	}

	for _, name := range []string{"a b", "a\tb", "f(", "f)"} {
		if out, _, code := runCmd(t, "occurrences", "-root", py, name); code != 2 || out != "" {
			t.Errorf("occurrences %q: exit %d: %s", name, code, out)
		}
	}
	out, stderr, code := runCmd(t, "occurrences", "-root", py, "a.f")
	if code != 0 || !strings.Contains(out, `"reason":"dotted-name"`) || strings.Contains(out, "unmeasured-dialect") {
		t.Errorf("occurrences a.f: exit %d: %s%s", code, out, stderr)
	}
	if err := validator(t, "occurrences")([]byte(out)); err != nil {
		t.Error(err, out)
	}

	out, stderr, code = runCmd(t, "tasks", "-root", rust)
	if code != 0 || !strings.Contains(out, `"reason": "no-go-file"`) {
		t.Errorf("tasks: exit %d: %s%s", code, out, stderr)
	}
	if err := validator(t, "tasks")([]byte(out)); err != nil {
		t.Error(err, out)
	}

	// A TypeScript-only tree already names its files, so only its status is pinned here.
	for root, want := range map[string]struct {
		code   int
		reason string
	}{py: {0, `"no-javascript-module"`}, ts: {1, `"typescript"`}} {
		out, stderr, code = runCmd(t, "unused-exports", "-root", root)
		if code != want.code || !strings.Contains(out, `"status": "unknown"`) || !strings.Contains(out, want.reason) {
			t.Errorf("unused-exports: exit %d: %s%s", code, out, stderr)
		}
		if err := validator(t, "unused-exports")([]byte(out)); err != nil {
			t.Error(err, out)
		}
	}

	// Every value the verbs can report is still accepted.
	out, stderr, code = runCmd(t, "dialects", "-json")
	var listed struct {
		Dialects []struct {
			ID string `json:"id"`
		} `json:"dialects"`
	}
	if err := json.Unmarshal([]byte(out), &listed); err != nil || code != 0 || len(listed.Dialects) == 0 {
		t.Fatalf("dialects: exit %d: %v %s", code, err, stderr)
	}
	for _, d := range listed.Dialects {
		if _, stderr, code := runCmd(t, "find", "-root", py, "-dialect", d.ID, "f"); code != 0 {
			t.Errorf("find -dialect %s: exit %d: %s", d.ID, code, stderr)
		}
	}
	for _, kind := range extractor.CanonicalKinds() {
		if _, stderr, code := runCmd(t, "find", "-root", py, "-kind", kind, "f"); code != 0 {
			t.Errorf("find -kind %s: exit %d: %s", kind, code, stderr)
		}
	}
}
