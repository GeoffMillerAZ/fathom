package langroute

import (
	"os"
	"path/filepath"
	"testing"
)

// Both dispatch orders read a Go template, and neither reads a chart's.
func TestGoTemplateBothOrders(t *testing.T) {
	r, err := NewRouter()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("name: c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	idx := &SiblingIndex{chartDirs: map[string]struct{}{".": {}}}
	content := []byte("{{ define \"a\" }}x{{ end }}\n")
	for path, want := range map[string]bool{
		"a.gotmpl": true, "a.gohtml": true, "a.tmpl": true, "a.html": true,
		"templates/a.gotmpl": false, "templates/a.gohtml": false,
	} {
		one, ok := r.Resolve(root, path, content)
		if got := ok && one == r.goTemplate; got != want {
			t.Errorf("Resolve %s: Go template %v, want %v", path, got, want)
		}
		two, _, ok, _ := r.ResolveExtractor(path, content, idx)
		if got := ok && two == r.goTemplate; got != want {
			t.Errorf("ResolveExtractor %s: Go template %v, want %v", path, got, want)
		}
	}
}
