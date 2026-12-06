package deps_test

// LX-69a (issue 440): needs -written and -written-exclude. A provider file a
// consumer file names from the tree root is kept with the line that names
// it (W3); a Go file is listed, never kept (W3b); directories, patterns,
// missing names, links and .. segments are listed, never kept (W4); and
// without -written the report is the same bytes as before (W5). Fixtures are
// written from scratch (bar B3), at least three per rule.

import (
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// writtenOpt is checkOpt with -written and the given exclusions.
func writtenOpt(exclude ...string) deps.NeedsOptions {
	o := checkOpt(checkDeclared, "lib/tool")
	o.Written = true
	o.WrittenExclude = exclude
	return o
}

// writtenTree is checkTree with provider files only a written path can
// prove: lib/docs/{one,two,three}.md, lib/docs/x and lib/docs/x. (W2's
// trailing dot), lib/docs/sub/deep.txt.
func writtenTree(t *testing.T, docs map[string]string) string {
	t.Helper()
	root := checkTree(t)
	for name, body := range map[string]string{
		"lib/docs/one.md":       "1\n",
		"lib/docs/two.md":       "2\n",
		"lib/docs/three.md":     "3\n",
		"lib/docs/x":            "x\n",
		"lib/docs/x.":           "x.\n",
		"lib/docs/sub/deep.txt": "d\n",
	} {
		writeFile(t, root, name, body)
	}
	for name, body := range docs {
		writeFile(t, root, name, body)
	}
	return root
}

// writtenKept is the files kept by a written path, each with its one step.
func writtenKept(t *testing.T, r deps.NeedsReport) map[string]deps.NeedsStep {
	t.Helper()
	out := map[string]deps.NeedsStep{}
	for _, k := range r.Kept {
		if k.Reason != deps.NeedsWrittenPath {
			continue
		}
		if len(k.Chain) != 1 || k.Chain[0].Kind != deps.NeedsWrittenPath || k.Unit != k.Path || k.Label != "" {
			t.Errorf("written kept %+v: want one step of kind written path, unit the file, no label", k)
		}
		out[k.Path] = k.Chain[0]
	}
	return out
}

func writtenPaths(ns []deps.NeedsWrittenName) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Path+"@"+n.File)
	}
	return out
}

// W3: an occurrence names a regular non-Go provider file: it is kept with
// one step, the check reads it proven, and proven_written counts it.
func TestNeedsWrittenKeeps(t *testing.T) {
	root := writtenTree(t, map[string]string{
		"docs/a.md":      "# A\n\nSee lib/docs/one.md for more.\n",
		"README":         "lib/docs/two.md",
		"scripts/run.sh": "#!/bin/sh\ncat \"lib/docs/three.md\"\ncat lib/docs/one.md\n",
	})
	got := needsRun(t, root, writtenOpt())
	kept := writtenKept(t, got)
	want := map[string]deps.NeedsStep{
		"lib/docs/one.md":   {File: "docs/a.md", Line: 3, Kind: deps.NeedsWrittenPath},
		"lib/docs/two.md":   {File: "README", Line: 1, Kind: deps.NeedsWrittenPath},
		"lib/docs/three.md": {File: "scripts/run.sh", Line: 2, Kind: deps.NeedsWrittenPath},
	}
	if len(kept) != len(want) {
		t.Fatalf("written kept %v, want %v", kept, want)
	}
	for p, s := range want {
		if kept[p] != s {
			t.Errorf("%s: step %+v, want %+v", p, kept[p], s)
		}
	}
	for _, r := range got.Reaches {
		if r.Kind == deps.NeedsWrittenPath {
			t.Errorf("a written path in reaches: %+v", r)
		}
	}
	c := got.Check
	if c.Counts.ProvenWritten == nil || *c.Counts.ProvenWritten != 3 {
		t.Errorf("proven_written %v, want 3", c.Counts.ProvenWritten)
	}
	if !slices.Contains(c.Unexplained, "lib/docs/x") || slices.Contains(c.Unexplained, "lib/docs/one.md") {
		t.Errorf("unexplained %v", c.Unexplained)
	}
	if got.NeedsWritten == nil || got.WrittenRead.Files == 0 || got.WrittenRead.Bytes == 0 {
		t.Errorf("written read %+v", got.NeedsWritten)
	}
}

// W2's boundary on both sides.
func TestNeedsWrittenBoundary(t *testing.T) {
	cases := map[string]bool{ // text -> lib/docs/one.md kept
		"lib/docs/one.md":           true,
		" lib/docs/one.md":          true,
		"=lib/docs/one.md":          true,
		"@lib/docs/one.md":          true,
		"x/lib/docs/one.md":         false,
		"${DIR}/lib/docs/one.md":    false,
		"../lib/docs/one.md":        false,
		"_lib/docs/one.md":          false,
		"-lib/docs/one.md":          false,
		"alib/docs/one.md":          false,
		"9lib/docs/one.md":          false,
		".lib/docs/one.md":          false,
		"lib/docs/one.md=x":         false, // the run goes on: another name
		"lib/docs/one.mdx":          false,
		"lib/docs/one.md/":          true,  // trailing slash removed
		"lib/docs/one.md.":          true,  // trailing dot removed
		"lib/docs/one.md...//..":    false, // a .. segment (round 3)
		"lib/docs/one.md, and more": true,
	}
	for text, want := range cases {
		t.Run(text, func(t *testing.T) {
			root := writtenTree(t, map[string]string{"docs/a.md": text})
			got := needsRun(t, root, writtenOpt())
			if _, kept := writtenKept(t, got)["lib/docs/one.md"]; kept != want {
				t.Errorf("%q: kept %v, want %v; missing %v", text, kept, want, writtenPaths(got.WrittenMissing))
			}
		})
	}
}

// W2: each excluded byte ends the run.
func TestNeedsWrittenExcludedBytes(t *testing.T) {
	for _, b := range []byte(" \t\n\v\f\r][\"'`():,;<>|#{}$\\") {
		root := writtenTree(t, map[string]string{"docs/a.md": "lib/docs/one.md" + string(b) + "tail"})
		got := needsRun(t, root, writtenOpt())
		_, kept := writtenKept(t, got)["lib/docs/one.md"]
		cut := b == '[' || b == '{' || b == '$'
		if kept == cut {
			t.Errorf("byte %q: kept %v, want %v (a run cut at [, { or $ is a pattern)", b, kept, !cut)
		}
		if cut && !slices.ContainsFunc(got.WrittenPatterns, func(n deps.NeedsWrittenName) bool {
			return n.Path == "lib/docs/one.md" && n.Why == deps.NeedsWrittenCut
		}) {
			t.Errorf("byte %q: patterns %+v", b, got.WrittenPatterns)
		}
	}
}

// W2: trailing dots and slashes, with both x and x. present: the text
// names x, never x.
func TestNeedsWrittenTrailingDots(t *testing.T) {
	for _, text := range []string{"lib/docs/x.", "lib/docs/x/", "lib/docs/x./.", "see lib/docs/x..."} {
		root := writtenTree(t, map[string]string{"docs/a.md": text + "\n"})
		kept := writtenKept(t, needsRun(t, root, writtenOpt()))
		if _, ok := kept["lib/docs/x"]; !ok || len(kept) != 1 {
			t.Errorf("%q: kept %v, want lib/docs/x alone", text, kept)
		}
	}
}

// W2: at the start and the end of a file, with no final newline, after a
// carriage return; the line counts newlines only.
func TestNeedsWrittenFileEdges(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		line int
	}{
		"start":           {"lib/docs/one.md is first\n", 1},
		"end no newline":  {"a\nb\nlast lib/docs/one.md", 3},
		"carriage return": {"a\r\nlib/docs/one.md\r\nb\r\n", 2},
		"only the name":   {"lib/docs/one.md", 1},
	} {
		root := writtenTree(t, map[string]string{"docs/a.md": tc.body})
		step, ok := writtenKept(t, needsRun(t, root, writtenOpt()))["lib/docs/one.md"]
		if !ok || step.Line != tc.line || step.File != "docs/a.md" {
			t.Errorf("%s: step %+v kept %v, want line %d", name, step, ok, tc.line)
		}
	}
}

// W1b: a file holding a NUL byte is not read, so what it names stays
// unexplained.
func TestNeedsWrittenNUL(t *testing.T) {
	for _, body := range []string{"\x00lib/docs/one.md\n", "lib/docs/one.md\x00", "a\nlib/docs/one.md\nb\x00c"} {
		root := writtenTree(t, map[string]string{"docs/a.bin": body})
		got := needsRun(t, root, writtenOpt())
		if len(writtenKept(t, got)) != 0 || !slices.Contains(got.Check.Unexplained, "lib/docs/one.md") {
			t.Errorf("%q: kept from a NUL file", body)
		}
		if !slices.Contains(got.WrittenUnread, deps.NeedsSkip{Path: "docs/a.bin", Reason: deps.NeedsWrittenNUL}) {
			t.Errorf("%q: unread %+v", body, got.WrittenUnread)
		}
	}
}

// W4: a .. segment, * and ?, a directory: listed, never kept.
func TestNeedsWrittenListed(t *testing.T) {
	for text, want := range map[string]struct {
		list string
		path string
		why  string
	}{
		"lib/docs/../docs/one.md": {"patterns", "lib/docs/../docs/one.md", deps.NeedsWrittenDotDot},
		"lib/../lib/docs/two.md":  {"patterns", "lib/../lib/docs/two.md", deps.NeedsWrittenDotDot},
		"lib/docs/sub/../x":       {"patterns", "lib/docs/sub/../x", deps.NeedsWrittenDotDot},
		"lib/docs/*.md":           {"patterns", "lib/docs/*.md", deps.NeedsWrittenGlob},
		"lib/docs/on?.md":         {"patterns", "lib/docs/on?.md", deps.NeedsWrittenGlob},
		"lib/docs/**":             {"patterns", "lib/docs/**", deps.NeedsWrittenGlob},
		"lib/docs/one.md[0]":      {"patterns", "lib/docs/one.md", deps.NeedsWrittenCut},
		"lib/docs/one.md{,.bak}":  {"patterns", "lib/docs/one.md", deps.NeedsWrittenCut},
		"lib/docs/one.md${SUF}":   {"patterns", "lib/docs/one.md", deps.NeedsWrittenCut},
		"lib/docs":                {"directories", "lib/docs", ""},
		"lib/docs/sub/":           {"directories", "lib/docs/sub", ""},
		"lib/a/testdata":          {"directories", "lib/a/testdata", ""},
		"lib/docs/none.md":        {"missing", "lib/docs/none.md", ""},
		"lib/docs/one.md/inner":   {"missing", "lib/docs/one.md/inner", ""},
		"lib/nowhere/x.txt":       {"missing", "lib/nowhere/x.txt", ""},
	} {
		root := writtenTree(t, map[string]string{"docs/a.md": "see " + text + "\n"})
		got := needsRun(t, root, writtenOpt())
		if k := writtenKept(t, got); len(k) != 0 {
			t.Errorf("%q kept %v", text, k)
		}
		list := map[string][]deps.NeedsWrittenName{"patterns": got.WrittenPatterns, "directories": got.WrittenDirectories, "missing": got.WrittenMissing}[want.list]
		if !slices.Contains(list, deps.NeedsWrittenName{Path: want.path, File: "docs/a.md", Line: 1, Why: want.why}) {
			t.Errorf("%q: %s %+v, want %s %q", text, want.list, list, want.path, want.why)
		}
		if got.Check.Verdict == deps.NeedsUnproven || !got.Complete {
			t.Errorf("%q: a listed name changed the reading: %+v", text, got.Stoppers)
		}
	}
}

// W4: a path through a symbolic link is listed, never kept or followed.
func TestNeedsWrittenLinks(t *testing.T) {
	root := writtenTree(t, map[string]string{"docs/a.md": "lib/ln/one.md\nlib/lnfile\nlib/docs/lnsub/deep.txt\n"})
	for name, target := range map[string]string{"lib/ln": "docs", "lib/lnfile": "docs/two.md", "lib/docs/lnsub": "sub"} {
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	got := needsRun(t, root, writtenOpt())
	if k := writtenKept(t, got); len(k) != 0 {
		t.Errorf("kept through a link: %v", k)
	}
	want := []string{"lib/docs/lnsub/deep.txt@docs/a.md", "lib/ln/one.md@docs/a.md", "lib/lnfile@docs/a.md"}
	if got := writtenPaths(got.WrittenLinks); !slices.Equal(got, want) {
		t.Errorf("links %v, want %v", got, want)
	}
}

// W1: a symbolic link outside the provider is not followed by the walk.
func TestNeedsWrittenWalkFollowsNoLink(t *testing.T) {
	outside := t.TempDir()
	writeFile(t, outside, "names.md", "lib/docs/one.md\n")
	root := writtenTree(t, map[string]string{"docs/real.md": "nothing\n"})
	for _, name := range []string{"docs/linked.md", "docs/linkdir"} {
		target := filepath.Join(outside, "names.md")
		if name == "docs/linkdir" {
			target = outside
		}
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, root, "docs/inner.md", "x\n")
	if err := os.Symlink("inner.md", filepath.Join(root, "docs", "inner-link.md")); err != nil {
		t.Fatal(err)
	}
	got := needsRun(t, root, writtenOpt())
	if k := writtenKept(t, got); len(k) != 0 {
		t.Errorf("kept through a link the walk followed: %v", k)
	}
}

// W3b: a Go file named is listed in written_go and changes nothing: its
// package is not needed, so it and its siblings stay as they were.
func TestNeedsWrittenGoFile(t *testing.T) {
	for _, text := range []string{"lib/b/b.go", "lib/b/b.go.", "`lib/_under/u.go`", "lib/tool/main_test.go"} {
		root := writtenTree(t, map[string]string{"docs/a.md": text + "\n"})
		writeFile(t, root, "lib/b/sibling.go", "package b\n")
		opt := writtenOpt()
		opt.Declared = nil
		got := needsRun(t, root, opt)
		if k := writtenKept(t, got); len(k) != 0 {
			t.Errorf("%q: a Go file kept: %v", text, k)
		}
		want := strings.Trim(strings.TrimRight(text, "."), "`")
		if !slices.ContainsFunc(got.WrittenGo, func(n deps.NeedsWrittenName) bool { return n.Path == want }) {
			t.Errorf("%q: written_go %+v", text, got.WrittenGo)
		}
		if slices.Contains(got.Needed, "lib/b") || !slices.Contains(got.Check.Unexplained, "lib/b/sibling.go") {
			t.Errorf("%q: needed %v unexplained %v", text, got.Needed, got.Check.Unexplained)
		}
	}
}

// W1b: a consumer file over the byte limit is not read: listed, never a
// stopper, never limits.reached.
func TestNeedsWrittenOverBytes(t *testing.T) {
	big := strings.Repeat("a", deps.NeedsMaxFileBytes) + "\nlib/docs/one.md\n"
	for _, name := range []string{"docs/big.md", "big.txt", "x/y/z/big.log"} {
		root := writtenTree(t, map[string]string{name: big})
		got := needsRun(t, root, writtenOpt())
		if len(writtenKept(t, got)) != 0 || !slices.Contains(got.WrittenUnread, deps.NeedsSkip{Path: name, Reason: deps.NeedsWrittenOverBytes}) {
			t.Errorf("%s: kept %v unread %+v", name, writtenKept(t, got), got.WrittenUnread)
		}
		if len(got.Limits.Reached) != 0 || len(got.Stoppers) != 0 {
			t.Errorf("%s: an unread written file stopped the reading: %v %+v", name, got.Limits.Reached, got.Stoppers)
		}
	}
}

// -written-exclude: a file, a directory, a path with a trailing slash; the
// exclusions are echoed, cleaned and sorted.
func TestNeedsWrittenExclude(t *testing.T) {
	docs := map[string]string{
		"docs/a.md":        "lib/docs/one.md\n",
		"keep/list.txt":    "lib/docs/two.md\n",
		"notes/n/three.md": "lib/docs/three.md\n",
	}
	for _, tc := range []struct {
		exclude []string
		kept    []string
		echo    []string
	}{
		{nil, []string{"lib/docs/one.md", "lib/docs/three.md", "lib/docs/two.md"}, []string{}},
		{[]string{"keep/list.txt"}, []string{"lib/docs/one.md", "lib/docs/three.md"}, []string{"keep/list.txt"}},
		{[]string{"notes"}, []string{"lib/docs/one.md", "lib/docs/two.md"}, []string{"notes"}},
		{[]string{"notes/n/", "docs/", "./docs"}, []string{"lib/docs/two.md"}, []string{"docs", "notes/n"}},
		{[]string{"absent/dir"}, []string{"lib/docs/one.md", "lib/docs/three.md", "lib/docs/two.md"}, []string{"absent/dir"}},
	} {
		root := writtenTree(t, docs)
		got := needsRun(t, root, writtenOpt(tc.exclude...))
		var kept []string
		for p := range writtenKept(t, got) {
			kept = append(kept, p)
		}
		slices.Sort(kept)
		if !slices.Equal(kept, tc.kept) || !slices.Equal(got.WrittenExclude, tc.echo) {
			t.Errorf("exclude %v: kept %v echo %v, want %v %v", tc.exclude, kept, got.WrittenExclude, tc.kept, tc.echo)
		}
	}
}

// Usage: an exclusion outside the root, -written-exclude without -written,
// and -written with provider ".".
func TestNeedsWrittenUsage(t *testing.T) {
	root := writtenTree(t, nil)
	bad := map[string]deps.NeedsOptions{
		"exclude above the root":   writtenOpt("../outside"),
		"exclude absolute":         writtenOpt("/etc"),
		"exclude climbing":         writtenOpt("docs/../../x"),
		"exclude the root":         writtenOpt("."),
		"exclude without written":  {Provider: "lib", WrittenExclude: []string{"docs"}},
		"provider dot":             {Provider: ".", Consumer: []string{"cmd/app"}, Written: true},
		"provider dot slash":       {Provider: "./", Consumer: []string{"cmd/app"}, Written: true},
		"provider dot, with check": {Provider: ".", Consumer: []string{"cmd/app"}, Written: true, Check: true},
	}
	for name, opt := range bad {
		if _, err := deps.Needs(t.Context(), os.DirFS(root), opt); !errors.Is(err, deps.ErrNeedsInput) {
			t.Errorf("%s: err %v, want ErrNeedsInput", name, err)
		}
	}
}

// W1: with -consumer the walk still reads the whole tree, and says so.
func TestNeedsWrittenConsumerDoesNotNarrow(t *testing.T) {
	root := writtenTree(t, map[string]string{"elsewhere/a.md": "lib/docs/one.md\n"})
	opt := writtenOpt()
	opt.Consumer = []string{"cmd/app"}
	got := needsRun(t, root, opt)
	if _, ok := writtenKept(t, got)["lib/docs/one.md"]; !ok || !strings.Contains(got.WrittenRead.Scope, "-consumer does not narrow it") {
		t.Errorf("kept %v scope %q", writtenKept(t, got), got.WrittenRead.Scope)
	}
}

// W5: -written changes no stopper, complete value, needed directory or
// absent target, and a file the view keeps keeps its own reason.
func TestNeedsWrittenChangesNoVerdictRule(t *testing.T) {
	docs := map[string]string{"docs/a.md": "lib/docs/one.md lib/tool/assets/x.txt lib/c/c.go lib/a lib/zz/gone.txt\n"}
	for name, mutate := range map[string]func(root string){
		"pass":   func(string) {},
		"absent": func(root string) { _ = os.RemoveAll(filepath.Join(root, "lib", "c")) },
		"unproven": func(root string) {
			writeFile(t, root, "go.work", "go 1.24\n\nuse .\n")
		},
	} {
		root := writtenTree(t, docs)
		mutate(root)
		without := needsRun(t, root, checkOpt(checkDeclared, "lib/tool"))
		with := needsRun(t, root, writtenOpt())
		if with.Complete != without.Complete || !slices.Equal(with.Needed, without.Needed) ||
			!slices.Equal(with.Stoppers, without.Stoppers) || !slices.Equal(with.Check.Absent, without.Check.Absent) {
			t.Errorf("%s: -written changed the reading", name)
		}
		for _, k := range with.Kept {
			if k.Path == "lib/tool/assets/x.txt" && k.Reason != deps.NeedsEmbed {
				t.Errorf("%s: an embedded file kept as %q", name, k.Reason)
			}
		}
	}
}

// W5: without -written the report has no written key, and the check no
// proven_written; with it, every list is present, empty when empty.
func TestNeedsWrittenAbsentWithoutFlag(t *testing.T) {
	root := writtenTree(t, map[string]string{"docs/a.md": "lib/docs/one.md\n"})
	for _, opt := range []deps.NeedsOptions{{Provider: "lib"}, checkOpt(checkDeclared, "lib/tool")} {
		b, err := json.Marshal(needsRun(t, root, opt))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "written") {
			t.Errorf("a written key without -written: %s", b)
		}
	}
	opt := deps.NeedsOptions{Provider: "lib", Written: true}
	b, err := json.Marshal(needsRun(t, root, opt))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"written_exclude", "written_read", "written_go", "written_directories", "written_patterns", "written_missing", "written_links", "written_unread"} {
		if !strings.Contains(string(b), `"`+key+`":`) {
			t.Errorf("no %s under -written without -check", key)
		}
	}
	if strings.Contains(string(b), "proven_written") {
		t.Error("proven_written without -check")
	}
}

// B4: mutations, each with its stated result.
func TestNeedsWrittenMutations(t *testing.T) {
	base := map[string]string{"docs/a.md": "lib/docs/one.md\nlib/docs/two.md\nlib/docs/three.md\nlib/docs/x\nlib/docs/x.\nlib/docs/sub/deep.txt\n"}
	run := func(root string, exclude ...string) deps.NeedsReport {
		return needsRun(t, root, writtenOpt(exclude...))
	}
	root := writtenTree(t, base)
	if err := os.Remove(filepath.Join(root, "lib", "docs", "x.")); err != nil { // no text names x. (W2)
		t.Fatal(err)
	}
	before := run(root)
	if before.Check.Verdict != deps.NeedsPass || *before.Check.Counts.ProvenWritten != 5 {
		t.Fatalf("base: verdict %q proven_written %d unexplained %v", before.Check.Verdict, *before.Check.Counts.ProvenWritten, before.Check.Unexplained)
	}
	// Delete a file kept only by a written path: the check reads as before
	// and the name moves to written_missing.
	if err := os.Remove(filepath.Join(root, "lib", "docs", "two.md")); err != nil {
		t.Fatal(err)
	}
	got := run(root)
	if got.Check.Verdict != deps.NeedsPass || *got.Check.Counts.ProvenWritten != 4 ||
		!slices.Contains(got.WrittenMissing, deps.NeedsWrittenName{Path: "lib/docs/two.md", File: "docs/a.md", Line: 2}) {
		t.Errorf("delete: verdict %q proven_written %d missing %+v", got.Check.Verdict, *got.Check.Counts.ProvenWritten, got.WrittenMissing)
	}
	// Add a stray non-Go provider file and name it in a consumer document:
	// it reads proven and proven_written grows (W6: a name is not a use).
	writeFile(t, root, "lib/docs/stray.txt", "s\n")
	writeFile(t, root, "docs/b.md", "lib/docs/stray.txt\n")
	got = run(root)
	if got.Check.Verdict != deps.NeedsPass || *got.Check.Counts.ProvenWritten != 5 {
		t.Errorf("stray named: verdict %q proven_written %d", got.Check.Verdict, *got.Check.Counts.ProvenWritten)
	}
	// Remove the naming line: unexplained.
	writeFile(t, root, "docs/b.md", "nothing\n")
	got = run(root)
	if got.Check.Verdict != deps.NeedsFail || !slices.Equal(got.Check.Unexplained, []string{"lib/docs/stray.txt"}) {
		t.Errorf("line removed: verdict %q unexplained %v", got.Check.Verdict, got.Check.Unexplained)
	}
	// Name it only in an excluded file: unexplained.
	writeFile(t, root, "keep/list.txt", "lib/docs/stray.txt\n")
	got = run(root, "keep/list.txt")
	if got.Check.Verdict != deps.NeedsFail || !slices.Equal(got.Check.Unexplained, []string{"lib/docs/stray.txt"}) {
		t.Errorf("named only in an excluded file: verdict %q unexplained %v", got.Check.Verdict, got.Check.Unexplained)
	}
}

// B6: sorted lists and the same bytes on a second run, bytes read reported.
func TestNeedsWrittenDeterministic(t *testing.T) {
	root := writtenTree(t, map[string]string{
		"z.md":      "lib/docs/none lib/docs lib/docs/*.md lib/b/b.go lib/docs/one.md\n",
		"a.md":      "lib/docs/zz lib/a lib/docs/../x lib/c/c.go lib/docs/one.md\n",
		"m/b.bin":   "\x00",
		"m/c.md":    "lib/docs/aa lib/docs/sub lib/docs/?\n",
		".git/HEAD": "lib/docs/two.md\n",
	})
	var first []byte
	for i := range 2 {
		got := needsRun(t, root, writtenOpt())
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = b
		} else if string(b) != string(first) {
			t.Error("a second run differs")
		}
		for name, l := range map[string][]deps.NeedsWrittenName{"go": got.WrittenGo, "directories": got.WrittenDirectories,
			"patterns": got.WrittenPatterns, "missing": got.WrittenMissing} {
			if len(l) < 2 || !slices.IsSortedFunc(l, func(a, b deps.NeedsWrittenName) int {
				return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.File, b.File))
			}) {
				t.Errorf("%s not sorted or short: %+v", name, l)
			}
		}
		if got.WrittenRead.Bytes == 0 {
			t.Error("bytes read not reported")
		}
		if _, ok := writtenKept(t, got)["lib/docs/two.md"]; ok {
			t.Error("a .git directory was read")
		}
		if step := writtenKept(t, got)["lib/docs/one.md"]; step.File != "a.md" {
			t.Errorf("chain %+v, want the first file in walk order", step)
		}
	}
}

// B6: W1's limits never change the verdict of the check walk: a consumer
// file over the limit that names nothing reads pass, one that names a
// provider file reads fail with the file in written_unread.
func TestNeedsWrittenLimitsKeepTheVerdict(t *testing.T) {
	big := strings.Repeat("a", deps.NeedsMaxFileBytes+1)
	root := writtenTree(t, map[string]string{"docs/a.md": "lib/docs/one.md lib/docs/two.md lib/docs/three.md lib/docs/x lib/docs/sub/deep.txt\n", "docs/big.md": big})
	if err := os.Remove(filepath.Join(root, "lib", "docs", "x.")); err != nil {
		t.Fatal(err)
	}
	got := needsRun(t, root, writtenOpt())
	if got.Check.Verdict != deps.NeedsPass || !slices.Contains(got.WrittenUnread, deps.NeedsSkip{Path: "docs/big.md", Reason: deps.NeedsWrittenOverBytes}) {
		t.Errorf("names nothing: verdict %q unread %+v unexplained %v", got.Check.Verdict, got.WrittenUnread, got.Check.Unexplained)
	}
	writeFile(t, root, "lib/docs/only-big.txt", "b\n")
	writeFile(t, root, "docs/big.md", big+"\nlib/docs/only-big.txt\n")
	got = needsRun(t, root, writtenOpt())
	if got.Check.Verdict != deps.NeedsFail || !slices.Equal(got.Check.Unexplained, []string{"lib/docs/only-big.txt"}) ||
		!slices.Contains(got.WrittenUnread, deps.NeedsSkip{Path: "docs/big.md", Reason: deps.NeedsWrittenOverBytes}) {
		t.Errorf("names a provider file: verdict %q unexplained %v unread %+v", got.Check.Verdict, got.Check.Unexplained, got.WrittenUnread)
	}
	// The written walk's own file limit: files past it are listed, and the
	// check walk, under the same limit, reads as it does without -written.
	// The module walk skips dot directories; the written walk reads them.
	for i := range 40 {
		writeFile(t, root, filepath.Join(".notes", "n"+string(rune('a'+i/26))+string(rune('a'+i%26))+".md"), "n\n")
	}
	plain := needsRun(t, root, checkOpt(checkDeclared, "lib/tool"))
	opt := writtenOpt()
	opt.MaxFiles = max(plain.Limits.FilesWalked, plain.Check.Counts.Files) + 1
	limited := needsRun(t, root, opt)
	plainOpt := checkOpt(checkDeclared, "lib/tool")
	plainOpt.MaxFiles = opt.MaxFiles
	plain = needsRun(t, root, plainOpt)
	if plain.Check.Verdict != deps.NeedsFail || limited.Check.Verdict != plain.Check.Verdict || len(limited.Limits.Reached) != 0 ||
		!slices.Equal(limited.Check.Unexplained, plain.Check.Unexplained) {
		t.Errorf("the written walk's limit changed the check: %q %q %v", limited.Check.Verdict, plain.Check.Verdict, limited.Limits.Reached)
	}
	if !slices.ContainsFunc(limited.WrittenUnread, func(s deps.NeedsSkip) bool { return s.Reason == deps.NeedsWrittenMaxFiles }) {
		t.Errorf("no max_files entry past the written walk's limit: %+v", limited.WrittenUnread)
	}
}
