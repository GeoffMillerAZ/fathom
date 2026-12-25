package view_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestReadCSharpTestsFindsSeededFaults(t *testing.T) {
	const old = `class A {
  [Fact] void Gone() { Assert.True(a()); }
  [Fact] void Off() { Assert.True(b()); }
  [Test] void Weak() { Assert.That(c()); d().Should().BeTrue(); }
  [TestMethod] void Before() { Assert.IsTrue(e()); }
}
[TestClass]
class B {
  [TestMethod] void Kept() { Assert.IsTrue(f()); }
}
`
	const now = `class A {
  [Fact(Skip = "x")] void Off() { Assert.True(b()); }
  [Test] void Weak() { Assert.That(c()); }
  [TestMethod] void After() {
    Assert.IsTrue( e() ); // same
  }
}
[TestClass, Ignore]
class B {
  [TestMethod] void Kept() { Assert.IsTrue(f()); }
}
`
	read := func(now string) view.TestConservation {
		return view.ReadCSharpTests(context.Background(), []view.TestSource{{Path: "A.cs", Old: []byte(old), New: []byte(now)}})
	}
	at := func(line int, name string) view.TestPosition {
		return view.TestPosition{Path: "A.cs", Line: line, Name: name}
	}
	want := view.TestConservation{
		Removed:  []view.TestPosition{at(2, "A.Gone")},
		Renamed:  []view.TestMove{{Old: at(5, "A.Before"), New: at(4, "A.After")}},
		Skipped:  []view.TestPosition{at(2, "A.Off"), at(10, "B.Kept")},
		Weakened: []view.TestAssertions{{TestPosition: at(3, "A.Weak"), Before: 2, After: 1}},
		Unknown:  []view.ReviewSectionUnknown{},
	}
	if got := read(now); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}

	for src, reason := range map[string]string{
		"class A { [Fact] void T() {":     view.TestsUnparsed,
		"#if X\n#else\n#endif\n// Fact\n": "conditional-directives",
	} {
		got := read(src)
		unknown := []view.ReviewSectionUnknown{{Path: "A.cs", Side: "new", Reason: reason}}
		if len(got.Removed) != 0 || !reflect.DeepEqual(got.Unknown, unknown) {
			t.Errorf("%q: got %+v", src, got)
		}
	}
}
