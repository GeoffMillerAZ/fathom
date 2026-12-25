package view_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const escapedNames = "const \\u0061bc = 1;\nabc; o.\\u{61}bc; o.a\\u{000062}c;\n" +
	"class C { #\\u0061bc; }\nconst s = \"\\u0061bc\"; // \\u0061bc\n"

var escapedWant = []int{6, 20, 27, 39, 63}

func escapedOffsets(t *testing.T, path, name string) []int {
	t.Helper()
	got := view.ReadOccurrences(t.Context(), fstest.MapFS{path: {Data: []byte(escapedNames)}}, name, view.TreeOptions{})
	if len(got.Files) != 1 {
		t.Fatalf("%s: %+v", path, got)
	}
	var out []int
	for _, at := range got.Files[0].Ranges {
		out = append(out, at.StartByte)
	}
	return out
}

// An identifier written with an escape is the name it spells. The range is the
// authored one.
func TestScriptOccurrencesReadEscapedNames(t *testing.T) {
	for _, path := range []string{"a.js", "a.ts"} {
		got := append(escapedOffsets(t, path, "abc"), escapedOffsets(t, path, "#abc")...)
		slices.Sort(got)
		if !slices.Equal(got, escapedWant) {
			t.Errorf("%s: %v, want %v", path, got, escapedWant)
		}
	}
}

// The compiler gives the same starts. The fixture is ASCII, so its offsets are
// byte offsets.
func TestTypeScriptAgreesOnEscapedNameOccurrences(t *testing.T) {
	module := os.Getenv("FATHOM_TYPESCRIPT")
	if module == "" {
		t.Skip("FATHOM_TYPESCRIPT is not set")
	}
	cmd := exec.Command("node", "-e", `
const ts = require(process.argv[1]), src = require("fs").readFileSync(0, "utf8");
const file = ts.createSourceFile("a.ts", src, ts.ScriptTarget.Latest, true), out = [];
(function walk(n) {
  if ((ts.isIdentifier(n) || ts.isPrivateIdentifier(n)) && n.text.replace(/^#/, "") === "abc") out.push(n.getStart());
  ts.forEachChild(n, walk);
})(file);
console.log(JSON.stringify(out));`, module)
	cmd.Stdin = strings.NewReader(escapedNames)
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	if err := json.Unmarshal(raw, &got); err != nil || !slices.Equal(got, escapedWant) {
		t.Fatalf("compiler: %s %v, want %v", raw, err, escapedWant)
	}
}

// A dotted name is no identifier of these languages. Their files are refused,
// never read as holding no match.
func TestOccurrencesRefuseDottedNames(t *testing.T) {
	tree := fstest.MapFS{}
	for _, path := range []string{"a.py", "A.java", "a.ts", "a.tsx", "a.js", "a.mjs"} {
		tree[path] = &fstest.MapFile{Data: []byte("\n")}
	}
	got := view.ReadOccurrences(t.Context(), tree, "a.b", view.TreeOptions{})
	if got.FilesRead != 0 || len(got.Files) != 0 || len(got.Skipped) != len(tree) {
		t.Fatalf("dotted name: %+v", got)
	}
	for _, skip := range got.Skipped {
		if skip.Reason != view.SkipUnmeasuredDialect {
			t.Errorf("%+v", skip)
		}
	}
}
