package extractor

import (
	"context"
	"testing"
)

func TestScanJavaTests(t *testing.T) {
	src := `import org.junit.jupiter.api.*;
class A {
  @Test void one() { assertEquals(1, x()); verify(m).go(); fail(); other(); }
  @org.junit.jupiter.api.Test @Disabled void two() {}
  void helper() { assertTrue(true); }
  @Nested @Ignore class B { @ParameterizedTest void three(int i) { /* c */ } }
}
class C extends Base { @Test public void testA() {} void testB() {} public void testC(int i) {} public int testD() { return 0; } }
class D { public void testE() {} }
`
	got, reason := ScanJavaTests(context.Background(), []byte(src))
	if reason != "" || len(got) != 4 {
		t.Fatalf("got %+v %q", got, reason)
	}
	for i, want := range []JavaTest{{Name: "A.one", Line: 3, Assertions: 3}, {Name: "A.two", Line: 4, Skipped: true},
		{Name: "A.B.three", Line: 6, Skipped: true}, {Name: "C.testA", Line: 8}} {
		g := got[i]
		if g.Name != want.Name || g.Line != want.Line || g.Assertions != want.Assertions || g.Skipped != want.Skipped {
			t.Errorf("%d: got %+v want %+v", i, g, want)
		}
	}
	for src, want := range map[string]string{
		"class A { @Test void x( }":                           ScriptSyntaxError,
		"class A extends junit.framework.TestCase {}":         JavaJUnit3,
		"class A extends BaseTest { public void testX() {} }": JavaJUnit3,
		"import org.testng.annotations.Test; class A {}":      JavaOtherRunner,
	} {
		if _, reason := ScanJavaTests(context.Background(), []byte(src)); reason != want {
			t.Errorf("%q: got %q want %q", src, reason, want)
		}
	}
}
