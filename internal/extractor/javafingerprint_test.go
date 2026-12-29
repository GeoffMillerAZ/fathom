package extractor

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

func TestJavaContextReusesOnlyEquivalentHeaders(t *testing.T) {
	lease, err := tsengine.AcquireParser(context.Background(), "test:java-context", "java", "tree_sitter_java")
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	for _, doc := range []string{"", "/** @deprecated old */"} {
		src := []byte("class C { void a() {} " + doc + " void b() {} } class D { void c() {} }")
		tree, err := lease.Parser().Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		f := readJavaFacts(lease.Parser(), tree, src, func() (int, bool) { return 0, true })
		tree.Close()
		if f == nil || len(f.scopes) != 5 {
			t.Fatal("expected two classes and three methods")
		}
		member := func(i int) string { return f.context(f.scopes[i], f.scopes[i].bodyStart) }
		a, b, c := member(1), member(2), member(4)
		if (a == b) != (doc == "") || a == c || member(1) != a {
			t.Fatalf("wrong sibling, doc or enclosing class context with doc %q", doc)
		}
		if doc == "" {
			if allocs := testing.AllocsPerRun(100, func() { member(1); member(2) }); allocs != 0 {
				t.Fatalf("repeated sibling contexts allocated %v times per pair", allocs)
			}
		}
	}
}

// The context of every member is read without another pass over the file, so
// four times the members take about four times as long, not sixteen.
func TestJavaContextOfALargeClass(t *testing.T) {
	small, large := javaContextTime(t, 5000), javaContextTime(t, 20000)
	if large > 3*time.Second || large > 9*small {
		t.Errorf("contexts of 5000 members took %s, of 20000 members %s", small, large)
	}
}

// javaContextTime is the fastest of three reads of every context in a class of
// n methods.
func javaContextTime(t *testing.T, n int) time.Duration {
	t.Helper()
	var src strings.Builder
	src.WriteString("class C implements X {\n")
	for i := range n {
		fmt.Fprintf(&src, "void m%d() {}\n", i)
	}
	src.WriteString("}\n")
	lease, err := tsengine.AcquireParser(context.Background(), "test:java-context", "java", "tree_sitter_java")
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	tree, err := lease.Parser().Parse([]byte(src.String()))
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	var best time.Duration
	for try := range 3 {
		// Read again each time: a context keeps what it digested.
		f := readJavaFacts(lease.Parser(), tree, []byte(src.String()), func() (int, bool) { return 0, true })
		if f == nil || len(f.scopes) != n+1 {
			t.Fatal("the class was not read")
		}
		runtime.GC()
		start := time.Now()
		for _, r := range f.scopes {
			f.context(r, r.bodyStart)
		}
		if took := time.Since(start); try == 0 || took < best {
			best = took
		}
	}
	return best
}
