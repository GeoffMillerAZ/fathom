package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestTreeDeltaFacts(t *testing.T) {
	roots := [2]string{t.TempDir(), t.TempDir()}
	for i, src := range []map[string]string{
		{"Dockerfile": "FROM a:1\n", "gone/Dockerfile": "FROM g:1\n", "same/Dockerfile": "ARG B\nFROM $B\n"},
		{"Dockerfile": "FROM a:2\n", "new/Dockerfile": "FROM g:1\n", "same/Dockerfile": "ARG B\nFROM $B\n"},
	} {
		for name, body := range src {
			path := filepath.Join(roots[i], name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	run := func(flags ...string) []byte {
		var out bytes.Buffer
		if err := cmdTreeDelta(context.Background(), append(flags, roots[0], roots[1]), &out); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	out := run("-facts")
	if strings.Contains(string(run()), `"facts"`) || !bytes.Equal(out, run("-facts")) {
		t.Fatal("facts must be opt-in and byte-equal on rerun")
	}
	var report struct {
		Facts view.FactDelta `json:"facts"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range report.Facts.Changes {
		if c.Template == "image.repository" || c.Template == "image.tag" {
			seen[c.Path+" "+c.Change] = true
		}
	}
	for _, want := range []string{"Dockerfile changed", "gone/Dockerfile removed", "new/Dockerfile added"} {
		if !seen[want] {
			t.Errorf("no %q row: %+v", want, report.Facts)
		}
	}
	if len(seen) != 3 || len(report.Facts.Unknown) != 0 {
		t.Errorf("an equal file has no rows: %+v", report.Facts)
	}
}
