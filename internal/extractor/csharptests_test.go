package extractor

import (
	"context"
	"testing"
)

func TestScanCSharpTests(t *testing.T) {
	const src = `namespace N;
class A {
  [Fact] void One() { Assert.Equal(1, f()); x.Should().Be(1); mock?.Verify(); CollectionAssert.AreEqual(a, b); g(); }
  [Xunit.TheoryAttribute(Skip = "s")] void Two() => Assert.True(a);
  [Test, Explicit] void Three() { }
  [Obsolete][NUnit.Framework.TestCase(1)] void Four(int i) { }
  [TestCaseSource(nameof(S))] void Five() { }
  [Ignore] class B { [TestMethod] void Six() { } [DataTestMethod] void Seven() { } }
  [Obsolete] void Helper() { Assert.Fail(); }
}
`
	got, reason := ScanCSharpTests(context.Background(), []byte(src))
	if reason != "" {
		t.Fatal(reason)
	}
	for i, want := range []CSharpTest{{Name: "A.One", Line: 3, Assertions: 4}, {Name: "A.Two", Line: 4, Skipped: true, Assertions: 1},
		{Name: "A.Three", Line: 5, Skipped: true}, {Name: "A.Four", Line: 6}, {Name: "A.Five", Line: 7},
		{Name: "A.B.Six", Line: 8, Skipped: true}, {Name: "A.B.Seven", Line: 8, Skipped: true}} {
		if i >= len(got) {
			t.Fatalf("only %d tests", len(got))
		}
		got[i].Body = ""
		if got[i] != want {
			t.Errorf("test %d: got %+v want %+v", i, got[i], want)
		}
	}
	if len(got) != 7 {
		t.Errorf("got %d tests", len(got))
	}

	body := func(b string) string {
		tests, _ := ScanCSharpTests(context.Background(), []byte("class A { [Fact] void T() "+b+" }"))
		return tests[0].Body
	}
	if body(`{ f(@"a\"); }`) != body("{ /* c */ f( @\"a\\\" ); // d\n }") || body(`{ f(@"a  b"); }`) == body(`{ f(@"a b"); }`) {
		t.Error("body digest")
	}

	for src, want := range map[string]string{
		"class A {\n#if X\n [Fact] void T() { }\n#endif\n}": CSharpConditional,
		"class A { [Fact] void T() {":                       ScriptSyntaxError,
		"class A { [Fact]\r void T() { } }":                 ScriptUnreadable,
		"class A {\n#if X\n#endif\n}":                       "",
		"class A {":                                         "",
	} {
		if _, reason := ScanCSharpTests(context.Background(), []byte(src)); reason != want {
			t.Errorf("%q: got %q want %q", src, reason, want)
		}
	}
}
