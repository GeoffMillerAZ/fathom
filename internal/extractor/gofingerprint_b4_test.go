package extractor

import "testing"

// b4Fixtures are LX-54 bar B4's 50 hand-written fixtures: two eligible
// declarations on one line, and the same line with one declaration's body
// (or value, or type expression) edited.
var b4Fixtures = []struct{ before, after, edited string }{
	{`func A() int { return 1 }; func B() int { return 2 }`, `func A() int { return 1 }; func B() int { return 3 }`, `B`},
	{`func A() int { return 1 }; func B() int { return 2 }`, `func A() int { return 1 }; func B() int { return 2 + 1 }`, `B`},
	{`func A() int { return 1 }; func B() int { return 2 }`, `func A() int { return 1 }; func B() int { x := 2; return x }`, `B`},
	{`func A() int { return 1 }; func B() int { return 2 }`, `func A() int { return 7 }; func B() int { return 2 }`, `A`},
	{`func A() int { return 1 }; func B() int { return 2 }`, `func A() int { return -1 }; func B() int { return 2 }`, `A`},
	{`var A = 1; var B = 2`, `var A = 1; var B = 20`, `B`},
	{`var A = 1; var B = 2`, `var A = 1; var B = 2 * 2`, `B`},
	{`var A = 1; var B = 2`, `var A = 1; var B = len("ab")`, `B`},
	{`var A = 1; var B = 2`, `var A = 0x1; var B = 2`, `A`},
	{`var A = 1; var B = 2`, `var A = (1); var B = 2`, `A`},
	{`const A = 1; const B = "b"`, `const A = 1; const B = "bb"`, `B`},
	{`const A = 1; const B = "b"`, "const A = 1; const B = `b`", `B`},
	{`const A = 1; const B = "b"`, `const A = 1; const B = "b" + "c"`, `B`},
	{`const A = 1; const B = "b"`, `const A = 2; const B = "b"`, `A`},
	{`const A = 1; const B = "b"`, `const A = 1.0; const B = "b"`, `A`},
	{`type A int; type B string`, `type A int; type B []string`, `B`},
	{`type A int; type B string`, `type A int; type B *string`, `B`},
	{`type A int; type B string`, `type A int; type B map[string]int`, `B`},
	{`type A int; type B string`, `type A int64; type B string`, `A`},
	{`type A int; type B string`, `type A uint; type B string`, `A`},
	{`func A() {}; var B = []int{1, 2}`, `func A() {}; var B = []int{1, 3}`, `B`},
	{`func A() {}; var B = []int{1, 2}`, `func A() {}; var B = []int{2, 1}`, `B`},
	{`func A() {}; var B = []int{1, 2}`, `func A() {}; var B = []int64{1, 2}`, `B`},
	{`func A() {}; var B = []int{1, 2}`, `func A() { return }; var B = []int{1, 2}`, `A`},
	{`func A() {}; var B = []int{1, 2}`, `func A() { _ = 0 }; var B = []int{1, 2}`, `A`},
	{`var A = "x"; func B() string { return "y" }`, `var A = "x"; func B() string { return "z" }`, `B`},
	{`var A = "x"; func B() string { return "y" }`, `var A = "x"; func B() string { return A }`, `B`},
	{`var A = "x"; func B() string { return "y" }`, `var A = "x"; func B() string { return A + "y" }`, `B`},
	{`var A = "x"; func B() string { return "y" }`, `var A = "xx"; func B() string { return "y" }`, `A`},
	{`var A = "x"; func B() string { return "y" }`, `var A = string("x"); func B() string { return "y" }`, `A`},
	{`type A struct{ X int }; type B struct{ Y int }`, `type A struct{ X int }; type B struct{ Y int; Z int }`, `B`},
	{`type A struct{ X int }; type B struct{ Y int }`, `type A struct{ X int }; type B struct{ Y string }`, `B`},
	{`type A struct{ X int }; type B struct{ Y int }`, `type A struct{ X int }; type B struct{ Q int }`, `B`},
	{`type A struct{ X int }; type B struct{ Y int }`, `type A struct{ X, W int }; type B struct{ Y int }`, `A`},
	{`type A struct{ X int }; type B struct{ Y int }`, "type A struct{ X int `json:\"x\"` }; type B struct{ Y int }", `A`},
	{`func (T) A() int { return 1 }; func (T) B() int { return 2 }`, `func (T) A() int { return 1 }; func (T) B() int { return 4 }`, `T.B`},
	{`func (T) A() int { return 1 }; func (T) B() int { return 2 }`, `func (T) A() int { return 1 }; func (T) B() int { return 2 - 0 }`, `T.B`},
	{`func (T) A() int { return 1 }; func (T) B() int { return 2 }`, `func (T) A() int { return 1 }; func (T) B() int { panic(2) }`, `T.B`},
	{`func (T) A() int { return 1 }; func (T) B() int { return 2 }`, `func (T) A() int { return 9 }; func (T) B() int { return 2 }`, `T.A`},
	{`func (T) A() int { return 1 }; func (T) B() int { return 2 }`, `func (T) A() int { return 1 << 1 }; func (T) B() int { return 2 }`, `T.A`},
	{`var A = func() int { return 1 }; var B = func() int { return 2 }`, `var A = func() int { return 1 }; var B = func() int { return 5 }`, `B`},
	{`var A = func() int { return 1 }; var B = func() int { return 2 }`, `var A = func() int { return 1 }; var B = func() int { return A() }`, `B`},
	{`var A = func() int { return 1 }; var B = func() int { return 2 }`, `var A = func() int { return 1 }; var B = func() int { return 2 + 2 }`, `B`},
	{`var A = func() int { return 1 }; var B = func() int { return 2 }`, `var A = func() int { return 0 }; var B = func() int { return 2 }`, `A`},
	{`var A = func() int { return 1 }; var B = func() int { return 2 }`, `var A = func() int { return 1 * 1 }; var B = func() int { return 2 }`, `A`},
	{`const A = 1 << 2; func B() { _ = 3 }`, `const A = 1 << 2; func B() { _ = 4 }`, `B`},
	{`const A = 1 << 2; func B() { _ = 3 }`, `const A = 1 << 2; func B() { _ = A }`, `B`},
	{`const A = 1 << 2; func B() { _ = 3 }`, `const A = 1 << 2; func B() { _, _ = 3, 3 }`, `B`},
	{`const A = 1 << 2; func B() { _ = 3 }`, `const A = 1 << 3; func B() { _ = 3 }`, `A`},
	{`const A = 1 << 2; func B() { _ = 3 }`, `const A = 2 << 2; func B() { _ = 3 }`, `A`},
}

// TestGoFingerprintB4TwoDeclarationsOnOneLine: the other declaration's values
// stay equal and the edited body value changes, 50 of 50.
func TestGoFingerprintB4TwoDeclarationsOnOneLine(t *testing.T) {
	if len(b4Fixtures) != 50 {
		t.Fatalf("%d fixtures, want 50", len(b4Fixtures))
	}
	for i, fx := range b4Fixtures {
		a := factsFor(t, "package p\n\n"+fx.before+"\n")
		b := factsFor(t, "package p\n\n"+fx.after+"\n")
		names := []string{"A", "B"}
		if fx.edited[0] == 'T' {
			names = []string{"T.A", "T.B"}
		}
		for _, name := range names {
			before, after := a[name], b[name]
			ok := after.Node != nil
			if !ok || before.Signature == "" || before.Body == "" {
				t.Fatalf("fixture %d: %s missing or without values: %+v", i, name, before)
			}
			if name == fx.edited {
				if before.Body == after.Body {
					t.Errorf("fixture %d: edited %s kept its body value", i, name)
				}
				continue
			}
			if before.Body != after.Body || before.Signature != after.Signature {
				t.Errorf("fixture %d: untouched %s changed", i, name)
			}
		}
	}
}
