package iacfacts

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A module check carries disclosures to readers that see no evidence, so an unread JSON file is named there.
func TestCheckIaCModuleDisclosesUnreadJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.tf.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := CheckIaCModule(IaCModuleQuery{Repo: os.DirFS(dir), Dir: "."})
	if err != nil || !slices.Contains(got.Disclosures, "main.tf.json is in the JSON syntax and was not read") {
		t.Fatalf("%q, %v", got.Disclosures, err)
	}
}
