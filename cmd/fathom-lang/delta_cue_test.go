package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Two CUE files with no package clause share the new path's logical owner.
func TestDeltaCUECommand(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{"old.cue": "x: 1\n", "new.cue": "x: 2\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if code := run(t.Context(), []string{"delta", "-root", root, "old.cue", "new.cue"}, nil, &out, &out); code != 0 {
		t.Fatalf("exit %d: %s", code, out.Bytes())
	}
	var doc deltaReport
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Entries) != 1 || doc.Entries[0].Kind != "changed" || doc.Entries[0].Identity.Name != "x" {
		t.Fatalf("delta: %s", out.Bytes())
	}
}
