package change_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

func align(t *testing.T, path string, base, ours, theirs []byte) change.Alignment {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	got, err := change.AlignFile(context.Background(), reader, path, base, ours, theirs)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// classes is "address class [format_only sides]" of each symbol and each gap that changed.
func classes(a change.Alignment) []string {
	var out []string
	for _, e := range a.Entries {
		name := e.Address
		if e.Kind == change.AlignGap {
			if e.Class == change.AlignUnchanged {
				continue
			}
			name = "gap:" + e.After
		}
		out = append(out, strings.TrimSpace(name+" "+e.Class+" "+strings.Join(e.FormatOnly, ",")))
	}
	return out
}

func TestAlignFileClassesGoSymbols(t *testing.T) {
	base := `package a

func Same() {}

func Ours() int { return 1 }

func Theirs() int { return 1 }

func Both() int { return 1 }

func Twin() int { return 1 }

func Gone() int { return 1 }

func Clash() int { return 1 }

func Dropped() int { return 1 }

// Doc.
func Docd() {}

func Fmt() int { return 1 }
`
	ours := strings.NewReplacer(
		"Ours() int { return 1", "Ours() int { return 2",
		"Both() int { return 1", "Both() int { return 2",
		"Twin() int { return 1", "Twin() int { return 2",
		"func Gone() int { return 1 }\n\n", "",
		"Clash() int { return 1", "Clash() int { return 2",
		"func Dropped() int { return 1 }\n\n", "",
		"// Doc.", "// Doc, more.",
		"Fmt() int { return 1 }", "Fmt() int {\n\treturn 1\n}",
	).Replace(base)
	theirs := strings.NewReplacer(
		"Theirs() int { return 1", "Theirs() int { return 2",
		"Both() int { return 1", "Both() int { return 3",
		"Twin() int { return 1", "Twin() int { return 2",
		"func Gone() int { return 1 }\n\n", "",
		"func Clash() int { return 1 }\n\n", "",
		"func Fmt", "func Added() {}\n\nfunc Fmt",
	).Replace(base)

	got := align(t, "a.go", []byte(base), []byte(ours), []byte(theirs))
	if got.Status != change.AlignComplete || got.Dialect != "go" {
		t.Fatalf("status %s %v, dialect %s", got.Status, got.Reasons, got.Dialect)
	}
	var symbols []string
	for _, line := range classes(got) {
		if rest, ok := strings.CutPrefix(line, "a.go#a."); ok {
			symbols = append(symbols, rest[:1+strings.Index(rest, " ")]+strings.SplitN(rest, " ", 2)[1])
		}
	}
	for i, s := range symbols {
		name, rest, _ := strings.Cut(s, " ")
		name, _, _ = strings.Cut(name, "~")
		symbols[i] = name + " " + rest
	}
	want := []string{
		"Added theirs", "Both both", "Clash removed_changed", "Docd ours ours", "Dropped ours",
		"Fmt ours ours", "Gone same", "Ours ours", "Same unchanged", "Theirs theirs", "Twin same",
	}
	if !slices.Equal(symbols, want) {
		t.Errorf("symbols:\n got %q\nwant %q", symbols, want)
	}
}

func TestAlignFilePythonBlocks(t *testing.T) {
	base := `import os


@wraps(os,
       1)
def f():
    def inner():
        return 1
    return inner


class C:
    x = 1

    def m(self):
        self.y = 1

    def n(self):
        pass
`
	ours := strings.NewReplacer("       1)", "       2)", "self.y = 1", "self.y = 2", "    def n", "    def o(self):\n        pass\n\n    def n").Replace(base)
	theirs := strings.NewReplacer("return 1", "return 2", "x = 1", "x = 2").Replace(base)
	got := classes(align(t, "p/m.py", []byte(base), []byte(ours), []byte(theirs)))
	want := []string{"p/m.py#m.C theirs", "p/m.py#m.C.m ours", "p/m.py#m.C.n unchanged", "p/m.py#m.C.o ours", "p/m.py#m.f both"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestAlignFileGapsPairByNeighbour(t *testing.T) {
	base := "package a\n\nfunc A() {}\n\n// loose\n\nfunc B() {}\n"
	ours := "package a\n\nfunc N() {}\n\nfunc A() {}\n\n// loose\n\nfunc B() {}\n"
	theirs := "package a\n\nfunc A() {}\n\n// looser\n\nfunc B() {}\n"
	var got []string
	for _, line := range classes(align(t, "a.go", []byte(base), []byte(ours), []byte(theirs))) {
		if strings.HasPrefix(line, "gap:") {
			got = append(got, line)
		}
	}
	// The gap after A keeps its identity although N was inserted before it.
	if len(got) != 2 || !strings.HasPrefix(got[0], "gap:a.go#a.A") || !strings.HasSuffix(got[0], " theirs") ||
		!strings.HasPrefix(got[1], "gap:a.go#a.N") || !strings.HasSuffix(got[1], " ours") {
		t.Errorf("gaps %q", got)
	}
}

func TestAlignFileAbsentSides(t *testing.T) {
	src := []byte("package a\n\nfunc A() {}\n")
	for name, c := range map[string]struct {
		base, ours, theirs []byte
		class              string
	}{
		"added by ours":     {nil, src, nil, change.AlignOurs},
		"added by both":     {nil, src, src, change.AlignSame},
		"removed by theirs": {src, src, nil, change.AlignTheirs},
		"removed changed":   {src, []byte("package a\n\nfunc A() { _ = 1 }\n"), nil, change.AlignRemovedChanged},
		"emptied":           {src, []byte{}, src, change.AlignOurs},
	} {
		got := align(t, "a.go", c.base, c.ours, c.theirs)
		i := slices.IndexFunc(got.Entries, func(e change.AlignEntry) bool { return e.Kind == change.AlignSymbol })
		if got.Status != change.AlignComplete || i < 0 || got.Entries[i].Class != c.class {
			t.Errorf("%s: %s %v %+v", name, got.Status, got.Reasons, got.Entries)
		}
	}
}

func TestAlignFileReadsUnknown(t *testing.T) {
	ok := []byte("package a\n\nfunc A() {}\n")
	for name, c := range map[string]struct {
		path, ours, reason string
	}{
		"syntax":  {"a.go", "package a\n\nfunc A( {\n", "ours:syntax-errors"},
		"chain":   {"a.py", "if x:\n    o.x = B = 1\n", "ours:chained-assignment"},
		"dialect": {"a.txt", "x", "ours:unadmitted-dialect"},
	} {
		got := align(t, c.path, nil, []byte(c.ours), ok)
		if got.Status != change.AlignUnknown || !slices.Contains(got.Reasons, c.reason) || len(got.Entries) != 0 {
			t.Errorf("%s: %s %q %d entries", name, got.Status, got.Reasons, len(got.Entries))
		}
	}
	if got := align(t, "a.go", nil, nil, nil); got.Status != change.AlignUnknown {
		t.Errorf("no side: %s", got.Status)
	}
}

func TestAlignFileGroupsOneAddress(t *testing.T) {
	goBase := "package a\n\nfunc init() { _ = 1 }\n\nfunc A() {}\n\nfunc init() { _ = 2 }\n\nvar _ = 1\n\nvar _ = 2\n"
	pyBase := `from typing import overload


class C:
    @property
    def p(self):
        return 1

    def m(self):
        a = b = 0

    @p.setter
    def p(self, v):
        self.v = v


if C:
    def f():
        return 1
else:
    def f():
        return 2
`
	for _, c := range []struct {
		path, base, ours, theirs, address, class string
		members                                  int
	}{
		{"a.go", goBase, strings.Replace(goBase, "_ = 1 }", "_ = 3 }", 1), strings.Replace(goBase, "_ = 2 }", "_ = 4 }", 1), "a.go#a.init", change.AlignBoth, 2},
		{"a.go", goBase, goBase, strings.Replace(goBase, "_ = 2 }", "_ = 4 }", 1), "a.go#a.init", change.AlignTheirs, 2},
		{"m.py", pyBase, strings.Replace(pyBase, "return 1\n\n    def m", "return 3\n\n    def m", 1), strings.Replace(pyBase, "self.v = v", "self.w = v", 1), "m.py#m.C.p", change.AlignBoth, 2},
		{"m.py", pyBase, strings.Replace(pyBase, "return 2", "return 3", 1), pyBase, "m.py#m.f", change.AlignOurs, 2},
	} {
		got := align(t, c.path, []byte(c.base), []byte(c.ours), []byte(c.theirs))
		i := slices.IndexFunc(got.Entries, func(e change.AlignEntry) bool { return e.Address == c.address })
		if got.Status != change.AlignComplete || i < 0 {
			t.Errorf("%s: %s %q %+v", c.address, got.Status, got.Reasons, got.Entries)
			continue
		}
		if e := got.Entries[i]; e.Class != c.class || len(e.Base) != c.members {
			t.Errorf("%s: %s with %d ranges, want %s with %d", c.address, e.Class, len(e.Base), c.class, c.members)
		}
	}
}

func TestAlignFileNamesEveryChainTarget(t *testing.T) {
	base := "if x:\n    A = B = C = 1\n\nB = 2\n"
	got := classes(align(t, "m.py", []byte(base), []byte(base), []byte(strings.Replace(base, "C = 1", "D = 1", 1))))
	want := []string{"m.py#m.A theirs", "m.py#m.B theirs", "m.py#m.C theirs", "m.py#m.D theirs"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestAlignFileChainTargetRanges(t *testing.T) {
	base := "A = B = C = 1\nB = 2\n"
	got := align(t, "m.py", []byte(base), []byte(base), []byte(base))
	if got.Status != change.AlignComplete {
		t.Fatalf("status %s: %v", got.Status, got.Reasons)
	}
	for _, c := range []struct {
		name string
		want []change.AlignRange
	}{{"A", []change.AlignRange{{0, 14}}}, {"B", []change.AlignRange{{0, 14}, {14, 20}}}, {"C", []change.AlignRange{{0, 14}}}} {
		address := "m.py#m." + c.name
		i := slices.IndexFunc(got.Entries, func(e change.AlignEntry) bool { return e.Address == address })
		if i < 0 {
			t.Errorf("missing %s", address)
			continue
		}
		e := got.Entries[i]
		for _, ranges := range [][]change.AlignRange{e.Base, e.Ours, e.Theirs} {
			if !slices.Equal(ranges, c.want) {
				t.Errorf("%s ranges %v, want %v", address, ranges, c.want)
			}
			for j, r := range ranges {
				if slices.Contains(ranges[:j], r) {
					t.Errorf("%s duplicate range %v", address, r)
				}
			}
		}
	}
}

func TestAlignFileChainFingerprintWithheld(t *testing.T) {
	base := []byte("A = B = C = 1\n")
	ours := []byte("A  = B = C = 1\n")
	got := align(t, "m.py", base, ours, base)
	if got.Status != change.AlignComplete {
		t.Fatalf("status %s: %v", got.Status, got.Reasons)
	}
	for _, name := range []string{"A", "B", "C"} {
		address := "m.py#m." + name
		i := slices.IndexFunc(got.Entries, func(e change.AlignEntry) bool { return e.Address == address })
		if i < 0 {
			t.Errorf("missing %s", address)
			continue
		}
		e := got.Entries[i]
		if e.Class != change.AlignOurs || len(e.FormatOnly) != 0 {
			t.Errorf("%s: class %s, format-only %v", address, e.Class, e.FormatOnly)
		}
	}
}

func TestAlignFileHoldsNoContentAndRepeats(t *testing.T) {
	base := []byte("package a\n\n// secretword\nconst K = \"hunter2\"\n")
	ours := []byte("package a\n\n// secretword\nconst K = \"hunter3\"\n")
	var first []byte
	for i := range 2 {
		raw, err := json.Marshal(align(t, "a.go", base, ours, base))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "hunter") || strings.Contains(string(raw), "secretword") {
			t.Fatalf("content in output: %s", raw)
		}
		if i == 0 {
			first = raw
		} else if string(first) != string(raw) {
			t.Error("a rerun differs")
		}
	}
}
