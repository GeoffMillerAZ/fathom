package extractor

// Issue #363 (engine fixes for Java, C#, Kotlin and C++ symbols): each test
// is one item's input, failing before its fix.

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

func engTypedExtract(t *testing.T, dialect, path, src string) []core.SymbolNode {
	t.Helper()
	e, err := NewTSExtractor(dialect)
	if err != nil {
		t.Fatalf("NewTSExtractor(%s): %v", dialect, err)
	}
	nodes, err := e.Extract("svc", path, []byte(src))
	if err != nil {
		t.Fatalf("extract %s: %v", path, err)
	}
	return nodes
}

// B4: a package annotation is not the package's name. tree-sitter-java puts
// the annotation before the name among package_declaration's children.
func TestEngTypedB4JavaPackageAnnotation(t *testing.T) {
	nodes := engTypedExtract(t, "java", "org/example/api/package-info.java", `@NonNullApi
package org.example.api;
import org.springframework.lang.NonNullApi;
`)
	if len(nodes) == 0 {
		t.Fatal("no symbols")
	}
	for _, n := range nodes {
		if n.Package != "org.example.api" {
			t.Errorf("%s %s: package %q, want org.example.api", n.Kind, n.Name, n.Package)
		}
	}
}
