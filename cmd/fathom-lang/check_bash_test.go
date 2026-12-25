package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The check verb gives the shell checker's verdict, not the pinned grammar's:
// a form the grammar rejects reads clean, one it accepts reads an error, and an
// undecided script is unknown with its reason.
func TestCheckBashVerdict(t *testing.T) {
	const shebang = "#!/bin/bash\n"
	root := t.TempDir()
	inputs := map[string]string{
		"valid.sh":     shebang + "x=$()\n",
		"invalid.sh":   shebang + "f() { }\n",
		"undecided.sh": shebang + "x=${ echo; }\n",
	}
	for name, content := range inputs {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "check", "-root", root, "valid.sh", "invalid.sh", "undecided.sh")
	if code != 0 || stderr != "" {
		t.Fatalf("check exit %d: %s", code, stderr)
	}
	var report struct {
		Files []struct {
			Checked, Clean, Incomplete bool
			Count                      int `json:"syntax_error_count"`
		}
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Files) != 3 {
		t.Fatalf("files = %+v", report.Files)
	}
	if f := report.Files[0]; !f.Checked || !f.Clean || f.Incomplete || f.Count != 0 {
		t.Errorf("valid = %+v", f)
	}
	if f := report.Files[1]; !f.Checked || f.Clean || f.Incomplete || f.Count != 1 {
		t.Errorf("invalid = %+v", f)
	}
	if f := report.Files[2]; f.Checked || f.Clean || !f.Incomplete || f.Count != 0 {
		t.Errorf("undecided = %+v", f)
	}

	// The reason is on the library result; the verb does not print notes.
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Extract(context.Background(), lang.File{Path: "undecided.sh", Src: []byte(inputs["undecided.sh"])})
	if err != nil {
		t.Fatal(err)
	}
	if res.SyntaxErrors != nil || !slices.Contains(res.Notes, "shell-syntax-unknown: function-substitution") {
		t.Errorf("syntax errors = %v, notes = %q", res.SyntaxErrors, res.Notes)
	}
	res, err = r.Extract(context.Background(), lang.File{Path: "invalid.sh", Src: []byte(inputs["invalid.sh"])})
	if err != nil {
		t.Fatal(err)
	}
	const note = "incomplete: shell-functions-unknown (syntax-error), function list and line ranges not proven"
	if !res.Incomplete || !slices.Contains(res.Notes, note) {
		t.Errorf("incomplete = %v, notes = %q", res.Incomplete, res.Notes)
	}
}
