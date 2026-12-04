package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

var needsFixture = filepath.Join("..", "..", "pkg", "lang", "deps", "testdata", "needs", "fixture")

// LX-67: the needs verb reads in the supervised child, prints the versioned
// report its schema describes, and exits 0 only when the set is complete.
// Regenerate deliberately: go test ./cmd/fathom-lang -run TestNeedsCommand -args -update-golden
func TestNeedsCommand(t *testing.T) {
	schemaOut, _, _ := runCmd(t, "schema", "needs")
	check := schemaChecker(t, "needs", []byte(schemaOut))
	out, errw, code := runCmd(t, "needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app")
	if code != 0 {
		t.Fatalf("needs exit %d: %s", code, errw)
	}
	if err := check([]byte(out)); err != nil {
		t.Fatalf("the report does not validate: %v", err)
	}
	checkGolden(t, "needs.json", []byte(out))
	var rep struct {
		SchemaVersion int  `json:"schema_version"`
		Complete      bool `json:"complete"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || rep.SchemaVersion != 1 || !rep.Complete {
		t.Fatalf("schema_version %d complete %v err %v", rep.SchemaVersion, rep.Complete, err)
	}
	// Two runs are byte-identical.
	if again, _, _ := runCmd(t, "needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app"); again != out {
		t.Error("two runs differ")
	}
	// A limit that is reached is a stopper: not complete, exit 1, still valid.
	out, _, code = runCmd(t, "needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app", "-max-files", "2")
	if code != 1 || !strings.Contains(out, `"U7-walk-limit"`) {
		t.Fatalf("max-files 2: exit %d\n%.400s", code, out)
	}
	if err := check([]byte(out)); err != nil {
		t.Fatalf("the limited report does not validate: %v", err)
	}
}

func TestNeedsCommandMisuse(t *testing.T) {
	for _, args := range [][]string{
		{"needs", "-root", needsFixture},
		{"needs", "-root", needsFixture, "-provider", "lib", "extra"},
		{"needs", "-root", needsFixture, "-provider", "lib", "-on-unknown", "guess"},
		{"needs", "-root", needsFixture, "-provider", "../outside"},
		{"needs", "-root", needsFixture, "-provider", "nowhere"},
	} {
		if _, errw, code := runCmd(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2 (%s)", args, code, errw)
		}
	}
}
