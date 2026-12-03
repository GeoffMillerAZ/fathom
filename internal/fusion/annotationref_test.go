package fusion_test

// Issue #363 item B3: an annotation written on the lines above a
// declaration's name is a modifier of that declaration (JLS 9.7.4), so the
// reference it makes originates from the declaration it annotates, never
// from the enclosing class, and a top-level class's annotation is not dropped.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/fusion"
)

func TestAnnotationAboveNameReferencesFromAnnotatedDeclaration(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, src string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("p/Outer.java", `package p;
@Marked
public class Outer {
    @Tracked
    public void run() {}

    @Logged
    private int count;

    public Page<Item>
        items() { return null; }

    @Nested
    static class Inner {}
}
`)
	write("p/Tracked.java", "package p;\npublic @interface Tracked {}\n")
	write("p/Logged.java", "package p;\npublic @interface Logged {}\n")
	write("p/Nested.java", "package p;\npublic @interface Nested {}\n")
	write("p/Marked.java", "package p;\npublic @interface Marked {}\n")
	write("p/Page.java", "package p;\npublic class Page<T> {}\n")
	write("p/Item.java", "package p;\npublic class Item {}\n")

	files, symbols := loadFileResolveFixture(t, dir, "java", fixtureFiles(t, dir, ".java"))
	edges, report := fusion.ResolveFileEdges(context.Background(), "java", dir, files, symbols)
	if report.Skipped {
		t.Fatalf("skipped: %s", report.SkipReason)
	}
	got := strings.Join(namedEdges(edges, symbols), "\n")
	for _, want := range []string{
		"p/Outer.java|Outer -> p/Marked.java|Marked",
		"p/Outer.java|Outer.run -> p/Tracked.java|Tracked",
		"p/Outer.java|count -> p/Logged.java|Logged",
		"p/Outer.java|Outer.items -> p/Page.java|Page",
		"p/Outer.java|Outer.Inner -> p/Nested.java|Nested",
	} {
		if !strings.Contains(got+"\n", want+"\n") {
			t.Errorf("missing edge %q; got:\n  %s", want, strings.ReplaceAll(got, "\n", "\n  "))
		}
	}
	for _, bad := range []string{
		"p/Outer.java|Outer -> p/Tracked.java|Tracked",
		"p/Outer.java|Outer -> p/Logged.java|Logged",
		"p/Outer.java|Outer -> p/Page.java|Page",
		"p/Outer.java|Outer -> p/Nested.java|Nested",
	} {
		if strings.Contains(got+"\n", bad+"\n") {
			t.Errorf("edge %q attributes a declaration's annotation to its enclosing class", bad)
		}
	}
}
