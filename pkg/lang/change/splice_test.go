package change_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

func spliceSides(t *testing.T, path string, sides [3][]byte) change.Splice {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	got, err := change.SpliceFile(context.Background(), reader, path, sides[0], sides[1], sides[2])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

const spliceBase = `package shop

import (
	"fmt"
	"strings"
)

const (
	Red = iota
	Green
)

const (
	Low  = 1
	High = 9
)

// Cart holds lines.
type Cart struct{ Lines []string }

// Add appends a line.
func (c *Cart) Add(line string) { c.Lines = append(c.Lines, strings.TrimSpace(line)) }

func price() int { return 1 }

func tax() int { return 2 }

func show() { fmt.Println("x") }
`

// edit replaces each old text of spliceBase by the new one after it.
func edit(t *testing.T, pairs ...string) string {
	t.Helper()
	out := spliceBase
	for i := 0; i < len(pairs); i += 2 {
		if strings.Count(out, pairs[i]) != 1 {
			t.Fatalf("%q is not once in the base", pairs[i])
		}
		out = strings.Replace(out, pairs[i], pairs[i+1], 1)
	}
	return out
}

func TestSpliceMerges(t *testing.T) {
	const last = "func show() { fmt.Println(\"x\") }\n"
	const priceLine, taxLine = "func price() int { return 1 }\n", "func tax() int { return 2 }\n"
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	for name, c := range map[string]struct{ base, ours, theirs, want string }{
		"adjacent symbols": {spliceBase, edit(t, "return 1", "return 3"), edit(t, "return 2", "return 4"), edit(t, "return 1", "return 3", "return 2", "return 4")},
		"both add at the end": {
			spliceBase, spliceBase + "\nfunc a() {}\n", spliceBase + "\n// b is new.\nfunc b() {}\n",
			spliceBase + "\nfunc a() {}\n\n// b is new.\nfunc b() {}\n",
		},
		"both add in the middle": {
			spliceBase, edit(t, priceLine, priceLine+"\nfunc a() {}\n"), edit(t, priceLine, priceLine+"\nfunc b() {}\n"),
			edit(t, priceLine, priceLine+"\nfunc a() {}\n\nfunc b() {}\n"),
		},
		"one new symbol on both sides": {
			spliceBase, spliceBase + "\nfunc a() {}\n", edit(t, "return 1", "return 3") + "\nfunc a() {}\n\nfunc b() {}\n",
			edit(t, "return 1", "return 3") + "\nfunc a() {}\n\nfunc b() {}\n",
		},
		"one new symbol in two places": {
			spliceBase, spliceBase + "\nfunc a() {}\n", edit(t, priceLine, priceLine+"\nfunc a() {}\n"),
			spliceBase + "\nfunc a() {}\n",
		},
		"imports in one block": {
			spliceBase,
			edit(t, "\t\"fmt\"\n", "\t\"fmt\"\n\t\"sort\"\n") + "\nfunc a() { sort.Ints(nil) }\n",
			edit(t, "\t\"fmt\"\n", "\t\"fmt\"\n\t\"os\"\n") + "\nfunc b() { os.Exit(1) }\n",
			edit(t, "\t\"fmt\"\n", "\t\"fmt\"\n\t\"os\"\n\t\"sort\"\n") + "\nfunc a() { sort.Ints(nil) }\n\nfunc b() { os.Exit(1) }\n",
		},
		"imports replaced beside a new one": {
			spliceBase,
			edit(t, "\t\"strings\"\n", "\ts \"example.org/strings\"\n", "strings.TrimSpace", "s.TrimSpace"),
			edit(t, "\t\"strings\"\n", "\t\"os\"\n\t\"strings\"\n") + "\nfunc b() { os.Exit(1) }\n",
			edit(t, "\t\"strings\"\n", "\ts \"example.org/strings\"\n\t\"os\"\n", "strings.TrimSpace", "s.TrimSpace") + "\nfunc b() { os.Exit(1) }\n",
		},
		"a removal beside an addition": {
			spliceBase, edit(t, taxLine+"\n", ""), edit(t, taxLine, taxLine+"\nfunc b() {}\n"),
			edit(t, taxLine, "func b() {}\n"),
		},
		"values in one block": {
			spliceBase, edit(t, "\tHigh = 9\n", "\tHigh = 9\n\tTop = 10\n"), edit(t, "\tHigh = 9\n", "\tHigh = 9\n\tMax = 11\n"),
			edit(t, "\tHigh = 9\n", "\tHigh = 9\n\tTop = 10\n\tMax = 11\n"),
		},
		"a comment between symbols": {
			spliceBase, edit(t, priceLine, "// Prices.\n\n"+priceLine), edit(t, "return 1", "return 3"),
			edit(t, priceLine, "// Prices.\n\nfunc price() int { return 3 }\n"),
		},
		"line endings follow the side that changed them": {
			spliceBase, crlf(spliceBase), edit(t, "return 1", "return 3"), crlf(edit(t, "return 1", "return 3")),
		},
		"a dropped final newline": {
			spliceBase, strings.TrimSuffix(spliceBase, "\n"), edit(t, last, "func show() { fmt.Print(\"x\") }\n"),
			strings.TrimSuffix(edit(t, last, "func show() { fmt.Print(\"x\") }\n"), "\n"),
		},
		"an added final newline": {
			strings.TrimSuffix(spliceBase, "\n"), strings.TrimSuffix(spliceBase, "\n") + "\n\nfunc a() {}", spliceBase,
			spliceBase + "\nfunc a() {}\n",
		},
		"a second init": {spliceBase, spliceBase + "\nfunc init() { tax() }\n\nfunc init() { price() }\n", edit(t, "return 1", "return 3"), edit(t, "return 1", "return 3") + "\nfunc init() { tax() }\n\nfunc init() { price() }\n"},
		"symbols one side moved": {
			spliceBase, edit(t, taxLine+"\n", "", priceLine, taxLine+"\n"+priceLine), spliceBase,
			edit(t, taxLine+"\n", "", priceLine, taxLine+"\n"+priceLine),
		},
		"a removed caller beside a new one": {
			strings.Replace(spliceBase, "return 2", "return old()", 1), edit(t, taxLine+"\n", ""),
			strings.Replace(spliceBase, "return 2", "return old()", 1) + "\nfunc a() int { return old() }\n",
			edit(t, taxLine+"\n", "") + "\nfunc a() int { return old() }\n",
		},
		"a parameter renamed beside a new call": {
			spliceBase, edit(t, "Add(line string) { c.Lines = append(c.Lines, strings.TrimSpace(line)) }", "Add(l string) { c.Lines = append(c.Lines, l, strings.TrimSpace(l)) }"),
			spliceBase + "\nfunc a(c *Cart) { c.Add(\"x\") }\n",
			edit(t, "Add(line string) { c.Lines = append(c.Lines, strings.TrimSpace(line)) }", "Add(l string) { c.Lines = append(c.Lines, l, strings.TrimSpace(l)) }") + "\nfunc a(c *Cart) { c.Add(\"x\") }\n",
		},
		"nothing changed":   {spliceBase, spliceBase, spliceBase, spliceBase},
		"mixed line ending": {spliceBase, edit(t, priceLine, crlf(priceLine)), edit(t, "return 2", "return 4"), edit(t, priceLine, crlf(priceLine), "return 2", "return 4")},
	} {
		t.Run(name, func(t *testing.T) {
			sides := [3][]byte{[]byte(c.base), []byte(c.ours), []byte(c.theirs)}
			got := spliceSides(t, "shop.go", sides)
			if got.Status != change.SpliceMerged || got.Reason != "" || got.At != "" {
				t.Fatalf("%s %s at %s", got.Status, got.Reason, got.At)
			}
			if string(got.Merged) != c.want {
				t.Errorf("merged:\n%s\nwant:\n%s", got.Merged, c.want)
			}
			if string(sides[0]) != c.base || string(sides[1]) != c.ours || string(sides[2]) != c.theirs {
				t.Error("an input was written to")
			}
		})
	}
}

// A comment next to a removed symbol leaves only when a side deleted it, and a
// deletion of one side is never undone.
func TestSpliceCommentBesideRemovedSymbol(t *testing.T) {
	const tax, section, show = "func tax() {}\n\n", "// Section.\n\n", "func show() {}\n"
	const head, duty, extra = "package shop\n\nfunc price() {}\n\n", "func duty() {}\n\n", "func extra() {}\n\n"
	const base = head + tax + section + show
	for name, c := range map[string]struct{ base, ours, theirs, want string }{
		"one removes the symbol, the other the comment":       {base, head + section + show, head + tax + show, head + show},
		"the comment stands before the symbol":                {head + section + tax + show, head + section + show, head + tax + show, head + show},
		"one removes the symbol, the other keeps both":        {base, head + section + show, base + "\nfunc a() {}\n", head + section + show + "\nfunc a() {}\n"},
		"one removes both":                                    {base, head + show, base + "\nfunc a() {}\n", head + show + "\nfunc a() {}\n"},
		"both remove the symbol, one the comment":             {base, head + section + show, head + show, ""},
		"both remove both, one adds":                          {base, head + show, head + extra + show, head + extra + show},
		"both remove the symbol, one adds, one drops comment": {base, head + show, head + extra + section + show, ""},
		"both remove the symbol, one edits the comment":       {base, head + show, head + "// Part.\n\n" + show, ""},
		"both rename alike, one drops the comment":            {base, head + duty + section + show, head + duty + show, ""},
	} {
		t.Run(name, func(t *testing.T) {
			for _, sides := range [][2]string{{c.ours, c.theirs}, {c.theirs, c.ours}} {
				got := spliceSides(t, "shop.go", [3][]byte{[]byte(c.base), []byte(sides[0]), []byte(sides[1])})
				if c.want == "" {
					if got.Reason != change.SpliceGap || got.At != "shop.go#shop.price" || got.Merged != nil {
						t.Errorf("got %s %q at %q:\n%s", got.Status, got.Reason, got.At, got.Merged)
					}
				} else if string(got.Merged) != c.want {
					t.Errorf("got %s %q, merged:\n%s\nwant:\n%s", got.Status, got.Reason, got.Merged, c.want)
				}
			}
		})
	}
	// Both add duty on another side of the comment. It stands where ours has it.
	held, moved := head+tax+section+duty+show, head+duty+section+show
	for _, c := range [][3]string{{held, moved, head + section + duty + show}, {moved, held, moved}} {
		if got := spliceSides(t, "shop.go", [3][]byte{[]byte(base), []byte(c[0]), []byte(c[1])}); string(got.Merged) != c[2] {
			t.Errorf("got %s %q, merged:\n%s\nwant:\n%s", got.Status, got.Reason, got.Merged, c[2])
		}
	}
}

func TestSpliceRefuses(t *testing.T) {
	const taxText = "func tax() int { return 2 }\n\n"
	seen := map[string]bool{}
	for name, c := range map[string]struct{ base, ours, theirs, reason, at string }{
		"changed twice":        {spliceBase, edit(t, "return 1", "return 3"), edit(t, "return 1", "return 4"), change.SpliceChangedTwice, "shop.go#shop.price"},
		"removed and changed":  {spliceBase, edit(t, taxText, ""), edit(t, "return 2", "return 4"), change.SpliceRemovedChanged, "shop.go#shop.tax"},
		"one name added twice": {spliceBase, spliceBase + "\nfunc a() {}\n", spliceBase + "\nfunc a() int { return 1 }\n", change.SpliceAddedTwice, "shop.go#shop.a"},
		"package clause":       {spliceBase, edit(t, "package shop", "package store"), spliceBase, change.SplicePackage, ""},
		"syntax error":         {spliceBase, spliceBase + "\nfunc a( {\n", spliceBase, change.SpliceUnread, ""},
		"comment changed twice": {
			spliceBase, edit(t, "func price", "// One.\n\nfunc price"), edit(t, "func price", "// Two.\n\nfunc price"),
			change.SpliceGap, "shop.go#Cart.Cart.Add",
		},
		"one path with two names": {
			spliceBase, edit(t, "\t\"fmt\"\n", "\t\"fmt\"\n\ta \"os\"\n") + "\nfunc a1() { a.Exit(1) }\n",
			edit(t, "\t\"fmt\"\n", "\t\"fmt\"\n\tb \"os\"\n") + "\nfunc b1() { b.Exit(1) }\n", change.SpliceImport, "os",
		},
		"two paths with one name": {
			spliceBase, edit(t, "\t\"fmt\"\n", "\t\"fmt\"\n\t\"crypto/rand\"\n") + "\nfunc a1() { rand.Read(nil) }\n",
			edit(t, "\t\"fmt\"\n", "\t\"fmt\"\n\t\"math/rand\"\n") + "\nfunc b1() { rand.Int() }\n", change.SpliceImport, "math/rand",
		},
		"one module at two major versions": {
			spliceBase, edit(t, "\t\"fmt\"\n", "\t\"example.org/m/v2/a\"\n\t\"fmt\"\n") + "\nfunc a1() { a.F() }\n",
			edit(t, "\t\"strings\"\n", "\t\"strings\"\n\n\t\"example.org/m/v3/b\"\n") + "\nfunc b1() { b.F() }\n", change.SpliceImport, "example.org/m/v3/b",
		},
		"a removed import in use": {
			spliceBase, edit(t, "\t\"fmt\"\n", "", "fmt.Println(\"x\")", ""), spliceBase + "\nfunc a() { fmt.Println() }\n", change.SpliceImport, "fmt",
		},
		"a type removed under a new method": {
			spliceBase + "\ntype T int\n", spliceBase, spliceBase + "\ntype T int\n\nfunc (T) M() {}\n", change.SpliceRemovedUsed, "T",
		},
		"a removed function in use": {spliceBase, edit(t, taxText, ""), spliceBase + "\nfunc a() { tax() }\n", change.SpliceRemovedUsed, "tax"},
		"a new call of a changed signature": {
			spliceBase, edit(t, "func price() int { return 1 }", "func price(n int) int { return n }"), spliceBase + "\nfunc a() int { return price() }\n",
			change.SpliceSignature, "price",
		},
		"a changed signature in a new variable": {
			spliceBase, edit(t, "func price() int { return 1 }", "func price(n int) int { return n }"), spliceBase + "\nvar a = price()\n",
			change.SpliceSignature, "price",
		},
		"a new call of a changed method": {
			spliceBase, edit(t, "Add(line string)", "Add(line string, n int)"), spliceBase + "\nfunc a(c *Cart) { c.Add(\"x\") }\n",
			change.SpliceSignature, "Cart.Add",
		},
		"a new use of a replaced name": {
			strings.Replace(spliceBase, "return 1", "return old()", 1), edit(t, "return 1", "return renamed()"),
			strings.Replace(spliceBase, "return 1", "return old()", 1) + "\nfunc a() int { return old() }\n", change.SpliceRemovedUsed, "old",
		},
		"one symbol renamed twice": {
			spliceBase, edit(t, "func tax()", "func duty()"), edit(t, "func tax()", "func levy()"), change.SpliceRenamedTwice, "shop.go#shop.tax",
		},
		"two new members under iota": {spliceBase, edit(t, "\tGreen\n", "\tGreen\n\tBlue\n"), edit(t, "\tGreen\n", "\tGreen\n\tPink\n"), change.SpliceConstOrder, "Blue"},
		"moved symbols": {
			spliceBase, edit(t, taxText, "", "func price", taxText+"func price"), edit(t, "return 1", "return 3"),
			change.SpliceOrder, "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, sides := range [][3]string{{c.base, c.ours, c.theirs}, {c.base, c.theirs, c.ours}} {
				got := spliceSides(t, "shop.go", [3][]byte{[]byte(sides[0]), []byte(sides[1]), []byte(sides[2])})
				if got.Status != change.SpliceRefused || got.Merged != nil || got.Reason != c.reason {
					t.Fatalf("got %s %q at %q, want %q\n%s", got.Status, got.Reason, got.At, c.reason, got.Merged)
				}
				if sides[1] == c.ours && got.At != c.at {
					t.Errorf("at %q, want %q", got.At, c.at)
				}
				if !slices.Contains(change.SpliceReasons(), got.Reason) {
					t.Errorf("reason %q is not in the closed list", got.Reason)
				}
				seen[got.Reason] = true
			}
		})
	}
	for name, got := range map[string]change.Splice{
		change.SpliceAbsent:     spliceSides(t, "shop.go", [3][]byte{[]byte(spliceBase), nil, []byte(spliceBase)}),
		change.SpliceNotGo:      spliceSides(t, "shop.ts", [3][]byte{[]byte("a = 1\n"), []byte("a = 1\n"), []byte("a = 1\n")}),
		change.SpliceBoundTwice: spliceSides(t, "shop.py", [3][]byte{[]byte("a = 1\n"), []byte("a = 1\na = 2\n"), []byte("b = 1\na = 1\n")}),
		change.SpliceIndent:     spliceSides(t, "shop.py", [3][]byte{[]byte("def f():\n    pass\n"), []byte("def f():\n  pass\n"), []byte("def f():\n    pass\n\n\ndef g():\n    pass\n")}),
	} {
		if got.Status != change.SpliceRefused || got.Reason != name || got.Merged != nil {
			t.Errorf("got %+v, want %s", got, name)
		}
		seen[name] = true
	}
	for _, reason := range change.SpliceReasons() {
		// No input is known to pass the other rules and still not parse.
		if !seen[reason] && reason != change.SpliceUnparsed {
			t.Errorf("no case refuses with %s", reason)
		}
	}
}
