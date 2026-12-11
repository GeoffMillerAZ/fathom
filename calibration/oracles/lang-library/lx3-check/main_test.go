package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func runSubjects(t *testing.T, subjects []map[string]any) []map[string]any {
	t.Helper()
	in, err := json.Marshal(subjects)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(bytes.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func source(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

// A request that does not ask for the tree verdict gets the observation the
// frozen receipts were made from: the new field is absent from it.
func TestObservationKeepsItsReceiptKeysUnlessTheTreeIsAsked(t *testing.T) {
	rows := runSubjects(t, []map[string]any{{"Path": "a.go", "Source": source("package a\n")}})
	if _, ok := rows[0]["tree_dependent"]; ok {
		t.Fatalf("tree verdict present without Tree: %v", rows[0])
	}
	for _, key := range []string{"dialect", "observed", "count", "native", "incomplete", "skipped", "positions"} {
		if _, ok := rows[0][key]; !ok {
			t.Fatalf("receipt key %q missing", key)
		}
	}
}

// The tree verdict is the door's own two-read test: a file whose reading
// changes when its ancestors hold markers is tree dependent.
func TestTreeVerdictNamesTheFilesTheTreeDecides(t *testing.T) {
	yaml := "apiVersion: v1\nkind: Service\nmetadata:\n  name: x\n"
	rows := runSubjects(t, []map[string]any{
		{"Path": "a.go", "Source": source("package a\n"), "Tree": true},
		{"Path": "stack/templates/service.yaml", "Source": source(yaml), "Tree": true},
		{"Path": "roles/x/tasks/main.yml", "Source": source("- name: a\n  debug: {}\n"), "Tree": true},
		{"Path": "notes.cue", "Source": source("a: 1\n"), "Tree": true},
	})
	want := []bool{false, true, true, true}
	for i, row := range rows {
		got, ok := row["tree_dependent"].(bool)
		if !ok || got != want[i] {
			t.Errorf("row %d: tree_dependent = %v, want %v (%v)", i, row["tree_dependent"], want[i], strings.TrimSpace(row["dialect"].(string)))
		}
	}
}
