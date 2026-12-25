package view_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestReadJavaTestsFindsSeededFaults(t *testing.T) {
	const old = `class A {
  @Test void gone() { assertTrue(a()); }
  @Test void off() { assertTrue(b()); }
  @Test void weak() { assertTrue(c()); assertTrue(d()); }
  @Test void before() { assertTrue(e()); }
  @Test void over() { assertTrue(f()); }
  @Test void over(int i) { assertTrue(g(i)); }
}
`
	const now = `class A {
  @Test @Disabled void off() { assertTrue(b()); }
  @Test void weak() { assertTrue(c()); }
  @Test void after() {
    assertTrue( e() ); // same
  }
  @Test void over(int i) { assertTrue(g(i)); }
}
`
	got := view.ReadJavaTests(context.Background(), []view.TestSource{{Path: "ATest.java", Old: []byte(old), New: []byte(now)}})
	at := func(line int, name string) view.TestPosition {
		return view.TestPosition{Path: "ATest.java", Line: line, Name: name}
	}
	want := view.TestConservation{
		Removed:  []view.TestPosition{at(2, "A.gone"), at(6, "A.over")},
		Renamed:  []view.TestMove{{Old: at(5, "A.before"), New: at(4, "A.after")}},
		Skipped:  []view.TestPosition{at(2, "A.off")},
		Weakened: []view.TestAssertions{{TestPosition: at(3, "A.weak"), Before: 2, After: 1}},
		Unknown:  []view.ReviewSectionUnknown{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}

	for src, reason := range map[string]string{
		"class A {":                   view.TestsUnparsed,
		"class A extends TestCase {}": "junit3",
		"class A extends BaseTest { public void testX() {} }": "junit3",
	} {
		got := view.ReadJavaTests(context.Background(), []view.TestSource{{Path: "ATest.java", Old: []byte(old), New: []byte(src)}})
		unknown := []view.ReviewSectionUnknown{{Path: "ATest.java", Side: "new", Reason: reason}}
		if len(got.Removed) != 0 || !reflect.DeepEqual(got.Unknown, unknown) {
			t.Errorf("%q: got %+v", src, got)
		}
	}
}

func TestReviewUnreadTestLanguage(t *testing.T) {
	in := view.ReviewInput{}
	for _, p := range []string{"a/ATest.kt", "src/main/kotlin/A.kt", "spec/a_spec.rb", "testdata/b_spec.rb", "test/a.py"} {
		in.Delta.Entries = append(in.Delta.Entries, view.DeltaEntry{Path: p})
	}
	var doc view.ReviewDoc
	view.AddReviewJavaTests(context.Background(), &doc, in)
	want := []view.ReviewSectionUnknown{{Path: "a/ATest.kt", Side: "old", Reason: view.TestsLanguageUnread},
		{Path: "spec/a_spec.rb", Side: "old", Reason: view.TestsLanguageUnread}}
	if !reflect.DeepEqual(doc.Tests.Unknown, want) {
		t.Fatalf("got %+v", doc.Tests.Unknown)
	}
}
