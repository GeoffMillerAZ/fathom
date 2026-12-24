package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var nonEmptySig = regexp.MustCompile(`"signature": "[^"]`)

const commentPy = "class C:\n    def f(self, a,  # private note\n          b=1):\n        pass\n\n    def g(self, a, b=1):\n        pass\n"

// LX-6 r3 F7: a comment between the parameters of a Python signature reaches no verb, in both modes. The reader
// leaves comment text out of a signature, so the skeleton and the outline keep the rest of it.
func TestCommentInSignatureStaysOutOfWindowAndSkeleton(t *testing.T) {
	root := t.TempDir()
	write(t, root, "m.py", commentPy)
	for _, mode := range [][]string{{"-in-process"}, {}} {
		wOut, wErr, code := runWindow(t, append(append([]string{}, mode...), "-root", root, "m.py:3", "m.py:6")...)
		if code != 0 {
			t.Fatalf("window %v: exit %d %s", mode, code, wErr)
		}
		if strings.Contains(wOut, "private note") {
			t.Errorf("window %v carries the comment:\n%s", mode, wOut)
		}
		sOut, sErr, code := runOutline(t, append(append([]string{"-skeleton"}, mode...), "-root", root, "m.py")...)
		if code != 0 {
			t.Fatalf("skeleton %v: exit %d %s", mode, code, sErr)
		}
		if strings.Contains(sOut, "private note") {
			t.Errorf("skeleton %v carries the comment:\n%s", mode, sOut)
		}
		if !strings.Contains(sOut, "C.f  def f(self, a, b=1):") || !strings.Contains(sOut, "C.g  def g(self, a, b=1):") {
			t.Errorf("skeleton %v must keep both signatures without the comment:\n%s", mode, sOut)
		}
		oOut, _, _ := runOutline(t, append(append([]string{}, mode...), "-root", root, "m.py")...)
		if strings.Contains(oOut, "private note") || !strings.Contains(oOut, "def f(self, a, b=1):") {
			t.Errorf("outline %v must print the signature without the comment:\n%s", mode, oOut)
		}
	}
	var eBuf, eErr bytes.Buffer
	if code := run(context.Background(), []string{"extract", "-in-process", "-root", root, "m.py"}, strings.NewReader(""), &eBuf, &eErr); code != 0 {
		t.Fatalf("extract: exit %d %s", code, eErr.String())
	}
	eOut := eBuf.String()
	if strings.Contains(eOut, "private note") || !strings.Contains(eOut, "def f(self, a, b=1):") {
		t.Errorf("extract must hold the signature without the comment:\n%s", eOut)
	}
}

// LX-6 r3 F8: a doc line inside an enclosing symbol's body (the doc of the field Greeter.Name) snaps to the field and
// reads found with Greeter in the breadcrumb, and the published description says so; a line outside every symbol
// body keeps none with an empty breadcrumb (the doc of Detached is not that case, its comment holds no symbol).
func TestWindowNestedDocLineStatusAndSchemaText(t *testing.T) {
	out, errw, code := runWindow(t, "-in-process", "-root", windowSrc, "-size", "3", "doc.go:7", "doc.go:4")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	q := decodeWindow(t, out)
	p := q[0].Plan
	if p == nil || p.Snapped == nil || !strings.HasSuffix(p.Snapped.Key, ".Name") || p.Status != "found" || len(p.Breadcrumb) == 0 || p.Breadcrumb[0].Key != "docs.Greeter" {
		t.Errorf("doc.go:7: %+v", p)
	}
	if p := q[1].Plan; p == nil || p.Status != "none" || len(p.Breadcrumb) != 0 {
		t.Errorf("doc.go:4, the doc of the top-level Greeter: %+v", p)
	}
	b, err := os.ReadFile(filepath.Join("schemas", "window.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, "outside every symbol body") || strings.Contains(s, "so a line in the doc block of the snapped symbol reads none") {
		t.Error("the window schema promises none and an empty breadcrumb for every doc line")
	}
	if !strings.Contains(usage, "outside every symbol body") {
		t.Error("the window help promises none and an empty breadcrumb for every doc line")
	}
}

// LX-6 r3 K132: a TypeScript and a Rust comment between parameters reach neither surface, and window carries no
// signature text at all (positions only). Go, whose reader rebuilds a signature without comments, keeps its signature
// in the skeleton.
func TestCommentInSignatureOtherDialects(t *testing.T) {
	root := t.TempDir()
	write(t, root, "m.ts", "export function f(a: number, // ts secret\n  b: number /* ts block */) {\n  return a;\n}\n\nexport function g(a: number, b: number) {\n  return b;\n}\n")
	write(t, root, "m.rs", "pub fn f(a: i32, // rs secret\n b: i32) -> i32 {\n    a\n}\n\npub fn g(a: i32, b: i32) -> i32 {\n    b\n}\n")
	write(t, root, "m.go", "package m\n\nfunc F(a int, b int) {}\n")
	for _, mode := range [][]string{{"-in-process"}, {}} {
		for _, c := range []struct{ file, secret, kept string }{{"m.ts", "secret", "g(a: number, b: number)"}, {"m.rs", "rs secret", "fn g(a: i32, b: i32)"}} {
			wOut, wErr, code := runWindow(t, append(append([]string{}, mode...), "-root", root, c.file+":2", c.file+":6")...)
			if code != 0 {
				t.Fatalf("window %s %v: exit %d %s", c.file, mode, code, wErr)
			}
			if strings.Contains(wOut, "secret") || strings.Contains(wOut, "ts block") || nonEmptySig.MatchString(wOut) {
				t.Errorf("window %s %v carries signature text:\n%s", c.file, mode, wOut)
			}
			sOut, sErr, code := runOutline(t, append(append([]string{"-skeleton"}, mode...), "-root", root, c.file)...)
			if code != 0 {
				t.Fatalf("skeleton %s %v: exit %d %s", c.file, mode, code, sErr)
			}
			if strings.Contains(sOut, "secret") || strings.Contains(sOut, "ts block") {
				t.Errorf("skeleton %s %v carries the comment:\n%s", c.file, mode, sOut)
			}
			if !strings.Contains(sOut, c.kept) {
				t.Errorf("skeleton %s %v must keep the separable signature %q:\n%s", c.file, mode, c.kept, sOut)
			}
			oOut, _, _ := runOutline(t, append(append([]string{}, mode...), "-root", root, c.file)...)
			if strings.Contains(oOut, "secret") || strings.Contains(oOut, "ts block") || !strings.Contains(oOut, c.kept) {
				t.Errorf("outline %s %v must print the signature without the comment:\n%s", c.file, mode, oOut)
			}
		}
		sOut, _, _ := runOutline(t, append(append([]string{"-skeleton"}, mode...), "-root", root, "m.go")...)
		if !strings.Contains(sOut, "func F(a int, b int)") {
			t.Errorf("go skeleton %v lost its signature:\n%s", mode, sOut)
		}
	}
}

// LX-6 r3 K166: a Markdown chunk's signature is its heading level (h1, h2, not a comment), so the skeleton keeps
// it; a code dialect's comment-bearing signature is still withheld.
func TestSkeletonKeepsDocChunkHeading(t *testing.T) {
	root := t.TempDir()
	write(t, root, "d.md", "# Title\n\ntext\n\n## Sub\n\nmore\n")
	for _, mode := range [][]string{{"-in-process"}, {}} {
		plain, _, _ := runOutline(t, append(append([]string{}, mode...), "-root", root, "d.md")...)
		skel, errw, code := runOutline(t, append(append([]string{"-skeleton"}, mode...), "-root", root, "d.md")...)
		if code != 0 {
			t.Fatalf("exit %d %s", code, errw)
		}
		if !strings.Contains(plain, "Sub  h2") {
			t.Fatalf("ordinary outline has no heading level to keep:\n%s", plain)
		}
		if !strings.Contains(skel, "Sub  h2") {
			t.Errorf("skeleton %v dropped the heading level of a DocChunk:\n%s", mode, skel)
		}
	}
}

// LX-6 r3 K163 K164 K165 K167: the texts say what the code does.
func TestDocTextsMatchBehavior(t *testing.T) {
	schema, err := os.ReadFile(filepath.Join("schemas", "window.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schema), "on a complete read") || !strings.Contains(usage, "on a complete read") {
		t.Error("the none/empty-breadcrumb promise must be scoped to a complete read")
	}
	if strings.Contains(usage, "no new file is acquired or parsed while") ||
		!strings.Contains(usage, "no new file is acquired (read-busy)") || !strings.Contains(usage, "still acquired and then not parsed") {
		t.Error("the window help must state the acquisition and extraction saturation boundaries separately")
	}
	if strings.Contains(usage, "it prints positions only, never a comment") || !strings.Contains(usage, "never comment text") {
		t.Error("the skeleton help must say positions for the doc span, never comment text")
	}
	types, err := os.ReadFile(filepath.Join("..", "..", "pkg", "lang", "types.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(types), `0 is "not known", never`) {
		t.Error("DocLine godoc contradicts itself: 0 is none or not known")
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "use-cases", "lang-library.md"))
	if err != nil {
		t.Fatal(err)
	}
	synopsis := usage[:strings.Index(usage, "\n\n")]
	block := strings.TrimPrefix(synopsis, "usage:\n")
	var verbatim []string
	for _, l := range strings.Split(block, "\n") {
		verbatim = append(verbatim, strings.TrimPrefix(l, "  "))
	}
	if !strings.Contains(string(doc), strings.Join(verbatim[:6], "\n")) {
		t.Errorf("lang-library.md usage block is not the help synopsis (extract, at, window, outline, links, inventory)")
	}
	for i, line := range strings.Split(usage, "\n") {
		if len(line) > 125 {
			t.Errorf("help line %d is %d chars, wrap at about 110", i, len(line))
		}
	}
}

// LX-6 r4 F7: a Markdown heading with an inline HTML comment keeps the comment out of window (snapped identifier,
// name, breadcrumb) and skeleton output, in both modes, with positions and the heading level kept; a heading with no
// comment keeps its name, and ordinary extract and outline still print the heading as read.
func TestMarkdownHeadingCommentStaysOutOfWindowAndSkeleton(t *testing.T) {
	root := t.TempDir()
	write(t, root, "d.md", "# Top\n\ntext\n\n## Title <!-- secret -->\n\nmore\n\n## Plain\n\nend\n")
	for _, mode := range [][]string{{"-in-process"}, {}} {
		wOut, wErr, code := runWindow(t, append(append([]string{}, mode...), "-root", root, "-size", "4", "d.md:6", "d.md:10")...)
		if code != 0 {
			t.Fatalf("window %v: exit %d %s", mode, code, wErr)
		}
		if strings.Contains(wOut, "secret") || strings.Contains(wOut, "<!--") {
			t.Errorf("window %v carries the heading comment:\n%s", mode, wOut)
		}
		q := decodeWindow(t, wOut)
		if len(q) != 2 || q[0].Plan == nil || q[0].Plan.Snapped == nil ||
			q[0].Plan.Snap != "symbol" || q[0].Plan.Start != 5 || q[0].Plan.End != 8 || len(q[0].Plan.Breadcrumb) == 0 {
			t.Fatalf("window %v must keep the plan's positions for the comment heading: %+v", mode, q)
		}
		if q[1].Plan == nil || q[1].Plan.Snapped == nil || q[1].Plan.Snapped.Key != "d.Plain" || !strings.Contains(wOut, `"name": "Plain"`) {
			t.Errorf("window %v must keep the name of a heading with no comment: %+v", mode, q[1])
		}
		sOut, sErr, code := runOutline(t, append(append([]string{"-skeleton"}, mode...), "-root", root, "d.md")...)
		if code != 0 {
			t.Fatalf("skeleton %v: exit %d %s", mode, code, sErr)
		}
		if strings.Contains(sOut, "secret") || strings.Contains(sOut, "<!--") {
			t.Errorf("skeleton %v carries the heading comment:\n%s", mode, sOut)
		}
		if !strings.Contains(sOut, "5-") || !strings.Contains(sOut, "5-8 doc=- section   h2\n") || !strings.Contains(sOut, "Plain  h2") {
			t.Errorf("skeleton %v must keep the position and level of the comment heading and the name of a plain one:\n%s", mode, sOut)
		}
		oOut, _, _ := runOutline(t, append(append([]string{}, mode...), "-root", root, "d.md")...)
		if !strings.Contains(oOut, "secret") {
			t.Errorf("ordinary outline %v changed:\n%s", mode, oOut)
		}
	}
	var eBuf, eErr bytes.Buffer
	if code := run(context.Background(), []string{"extract", "-in-process", "-root", root, "d.md"}, strings.NewReader(""), &eBuf, &eErr); code != 0 {
		t.Fatalf("extract: exit %d %s", code, eErr.String())
	}
	if !strings.Contains(eBuf.String(), "secret") {
		t.Errorf("ordinary extract changed:\n%s", eBuf.String())
	}
}

// LX-6 r4 K222: an MDX heading comment ({/* note */}) stays out of window and skeleton output like an HTML one.
func TestMDXHeadingCommentStaysOutOfWindowAndSkeleton(t *testing.T) {
	root := t.TempDir()
	write(t, root, "x.mdx", "# Top\n\ntext\n\n## Title {/* secret */}\n\nmore\n")
	for _, mode := range [][]string{{"-in-process"}, {}} {
		wOut, wErr, code := runWindow(t, append(append([]string{}, mode...), "-root", root, "-size", "4", "x.mdx:6")...)
		if code != 0 || strings.Contains(wOut, "secret") || strings.Contains(wOut, "/*") {
			t.Errorf("window %v: exit %d %s carries the comment:\n%s", mode, code, wErr, wOut)
		}
		sOut, _, code := runOutline(t, append(append([]string{"-skeleton"}, mode...), "-root", root, "x.mdx")...)
		if code != 0 || strings.Contains(sOut, "secret") || strings.Contains(sOut, "/*") || !strings.Contains(sOut, "5-") {
			t.Errorf("skeleton %v carries the comment or lost the position:\n%s", mode, sOut)
		}
	}
}
