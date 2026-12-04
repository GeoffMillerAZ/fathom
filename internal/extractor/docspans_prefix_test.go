package extractor

import (
	"fmt"
	"strings"
	"testing"
)

// TestDocSpansNativePrefixDoc (K491, R5's native half): rustc and Roslyn
// report a doc comment inside a declaration's prefix (prefix_doc_line), and the
// frozen filter reads 0 for it whatever the text scan says. Roslyn: any doc
// trivia after the first token and before the name's own token, on any line,
// at any depth (an attribute's arguments, a type's arguments), own-line or not.
// rustc: any outer doc comment after the lead at the item's level (not inside
// an attribute's tokens), the lead line included. Each expectation is the
// frozen filter's reading of the native tool's output for the same source;
// the controls bind.
func TestDocSpansNativePrefixDoc(t *testing.T) {
	for _, tc := range []struct {
		dialect, path, src string
		want               map[string]DocSpan // last name segment @ line
	}{
		{"rust", "k1.rs", "/// above\n#[inline] /// same line\npub fn k1() {}\n\n/// above2\n#[inline] /** same line block */\npub fn k2() {}\n\npub struct W {\n    /// above f\n    #[allow(unused)] /// trailing on attr\n    pub f: i32,\n}\n",
			map[string]DocSpan{"k1@3": {}, "k2@7": {}, "W@9": {}, "f@12": {}}},
		{"rust", "k2.rs", "/// above a\n#[inline]\n#[must_use] /// after second\npub fn a() -> i32 { 0 }\n\n/// above b\n#[cfg(any(/** in args */ test))]\npub fn b() {}\n\n/// above c\n#[inline] // plain\npub fn c() {}\n",
			map[string]DocSpan{"a@4": {}, "b@8": {6, 6}, "c@12": {10, 10}}},
		{"rust", "k3.rs", "/// above f\n#[inline] //// four slashes\npub fn f() {}\n\n/// above g\n#[inline] /**/\npub fn g() {}\n\n/// above h\n#[derive(Debug)]\n#[allow(dead_code)]\n/** doc block between */\npub struct H;\n\npub enum V {\n    /// above a\n    #[allow(unused)] /// trailing\n    A,\n    /// above b\n    B,\n}\n",
			map[string]DocSpan{"f@3": {1, 1}, "g@7": {5, 5}, "H@13": {}, "V@15": {}, "A@18": {}, "B@20": {19, 19}}},
		{"csharp", "k1.cs", "class C\n{\n    /// above\n    [Obsolete] /// same line\n    public void M() {}\n}\n",
			map[string]DocSpan{"C@1": {}, "M@5": {}}},
		{"csharp", "k2.cs", "class C\n{\n    /// above a\n    [Obsolete]\n    [Serializable] /// after second attr\n    public void A() {}\n\n    /// above b\n    [Attr(/** in args */ 1)]\n    public void B() {}\n\n    /// above c\n    public /// after modifier\n    void Cm() {}\n\n    /// above d\n    [Obsolete] // plain same line\n    public void D() {}\n}\n",
			map[string]DocSpan{"C@1": {}, "A@6": {}, "B@10": {}, "Cm@14": {}, "D@18": {16, 16}}},
		{"csharp", "k3.cs", "class C\n{\n    /// above e\n    public void /** before name */ E() {}\n\n    /// above g\n    public System.Collections.Generic.List</** in type args */ int> G() { return null; }\n\n    /// above h\n    [Obsolete] // plain\n    /** doc */ public void H() {}\n\n    /// above i\n    public int /// before name line\n        I;\n\n    /// above j\n    [Obsolete] /**/ public void J() {}\n\n    /// above k\n    [Obsolete] //// four\n    public void K() {}\n}\n",
			map[string]DocSpan{"C@1": {}, "E@4": {3, 3}, "G@7": {}, "H@11": {}, "I@15": {13, 13}, "J@18": {17, 17}, "K@22": {20, 20}}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			e, err := NewTSExtractor(tc.dialect)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			nodes, out, _, err := e.ExtractDoor("svc", tc.path, []byte(tc.src), DoorWant{DocSpans: true})
			if err != nil || len(out.DocSpans) != len(nodes) {
				t.Fatalf("%d spans for %d nodes, err %v", len(out.DocSpans), len(nodes), err)
			}
			got := map[string]DocSpan{}
			for i, n := range nodes {
				got[fmt.Sprintf("%s@%d", n.Name[strings.LastIndex(n.Name, ".")+1:], n.Line)] = out.DocSpans[i]
			}
			for k, w := range tc.want {
				g, ok := got[k]
				if !ok {
					t.Errorf("no node %s: %v", k, got)
					continue
				}
				if g != w {
					t.Errorf("%s reads %d-%d, the frozen filter on the native output %d-%d", k, g.Line, g.EndLine, w.Line, w.EndLine)
				}
			}
		})
	}
}
