package change_test

import (
	"context"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func receiptOf(t *testing.T, old, new fstest.MapFS, declared ...string) change.Receipt {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	opts := view.TreeOptions{}
	got, err := change.ReadReceipt(context.Background(), reader, old, new, declared, opts)
	if err != nil {
		t.Fatal(err)
	}
	again, err := change.ReadReceipt(context.Background(), reader, old, new, declared, opts)
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatalf("not equal on rerun: %v", err)
	}
	return got
}

// receiptLines is "change kind addresses declared" per region, then per moved region, then each unknown.
func receiptLines(r change.Receipt) []string {
	out := []string{r.Answer}
	for _, g := range slices.Concat(r.Regions, r.Moved) {
		line := g.Change + " " + g.Kind + " " + strings.Join(g.Addresses, " ")
		if !g.Declared && g.Change != change.ReceiptMoved {
			line += " undeclared"
		}
		out = append(out, line)
	}
	for _, u := range r.Unknown {
		out = append(out, "unknown "+u.Path+" "+u.Reason)
	}
	return out
}

func files(pairs ...string) fstest.MapFS {
	out := fstest.MapFS{}
	for i := 0; i < len(pairs); i += 2 {
		out[pairs[i]] = &fstest.MapFile{Data: []byte(pairs[i+1]), Mode: 0o644}
	}
	return out
}

func TestReadReceipt(t *testing.T) {
	const head = "package p\n\n"
	const a, b, c = "func A() {}\n", "func B() { _ = 1 }\n", "func C() {}\n"
	base := files("p.go", head+a+"\n"+c)
	gap := "changed gap p.go##<file>"
	executable := files("p.go", head+a+"\n"+c)
	executable["p.go"].Mode = 0o755
	for name, tc := range map[string]struct {
		old, new fstest.MapFS
		declared []string
		want     []string
	}{
		"an insert does not mark the later regions": {base, files("p.go", head+a+"\n"+b+"\n"+c),
			[]string{"p.go#p.B", "p.go##<file>"}, []string{"inside", gap, "added symbol p.go#p.B"}},
		"a new symbol nobody declared is outside": {base, files("p.go", head+a+"\n"+b+"\n"+c),
			[]string{"p.go##<file>"}, []string{"outside", gap, "added symbol p.go#p.B undeclared"}},
		"a deleted declared symbol is inside": {base, files("p.go", head+c),
			[]string{"p.go#p.A", "p.go##<file>"}, []string{"inside", gap, "removed symbol p.go#p.A"}},
		"moved bytes are stated": {files("p.go", head+a+"\n"+b), files("p.go", head+b+"\n"+a),
			nil, []string{"inside", "moved symbol p.go#p.A", "moved symbol p.go#p.B"}},
		"swapped inits leave their gaps": {files("p.go", head+"func init() { _ = 1 }\n\nfunc init() { _ = 2 }\n"),
			files("p.go", head+"func init() { _ = 2 }\n\nfunc init() { _ = 1 }\n"),
			nil, []string{"inside", "moved symbol p.go#p.init~e88745438888.1 p.go#p.init~e88745438888.2", "moved symbol p.go#p.init~e88745438888.1 p.go#p.init~e88745438888.2"}},
		"a symbol that crossed a renamed type's field moved": {
			files("p.go", head+"type T struct {\n\th int\n\ta int\n}\n"),
			files("p.go", head+"type U struct {\n\ta int\n}\n\ntype T struct {\n\th int\n}\n"),
			[]string{"p.go#T.T.a", "p.go#U.U.a", "p.go#p.U", "p.go##T", "p.go##<file>"},
			[]string{"inside", "changed gap p.go##<file>", "added gap p.go##U", "removed symbol p.go#T.T.a", "added symbol p.go#U.U.a", "moved gap p.go##T", "moved symbol p.go#T.T.h"}},
		"a mode change is undeclared": {base, executable,
			[]string{"p.go#p.A"}, []string{"outside", "mode file p.go undeclared"}},
		"no segment reader": {files("a.txt", "x\n"), files("a.txt", "y\n"),
			nil, []string{"unknown", "unknown a.txt no-segment-reader"}},
		"no segment reader, declared whole": {files("a.txt", "x\n"), files("a.txt", "y\n"),
			[]string{"a.txt"}, []string{"inside", "changed file a.txt"}},
		"a partial read": {base, files("p.go", "package p\n\nfunc (\n"),
			nil, []string{"unknown", "unknown p.go segment-incomplete"}},
		"an empty added file": {base, files("p.go", head+a+"\n"+c, "e.py", ""),
			nil, []string{"unknown", "unknown e.py language-not-admitted"}},
		"a removed file declared whole": {base, fstest.MapFS{},
			[]string{"p.go"}, []string{"inside", "removed gap p.go##<file>", "removed symbol p.go#p.A", "removed symbol p.go#p.C"}},
		"a container declares its own text": {files("p.go", head+"type T struct {\n\tF int\n}\n"), files("p.go", head+"type T struct { // x\n\tF int\n}\n"),
			[]string{"p.go#p.T"}, []string{"inside", "changed gap p.go##T"}},
		"one line with two names needs both": {files("p.go", head+"var x, y = 1, 2\n"), files("p.go", head+"var x, y = 1, 3\n"),
			[]string{"p.go#p.x"}, []string{"outside", "changed symbol p.go#p.x p.go#p.y undeclared"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := receiptLines(receiptOf(t, tc.old, tc.new, tc.declared...)); !slices.Equal(got, tc.want) {
				t.Errorf("got %q\nwant %q", got, tc.want)
			}
		})
	}
	var refused fs.FS
	if got, err := change.ReadReceipt(context.Background(), nil, refused, base, nil, view.TreeOptions{}); err != nil || got.Answer != change.ReceiptUnknown {
		t.Errorf("a refused tree read %s %v", got.Answer, err)
	}
	for _, bad := range []string{"", "../a", "a#", "a##", "a#b#c"} {
		if _, err := change.ReadReceipt(context.Background(), nil, base, base, []string{bad}, view.TreeOptions{}); err == nil {
			t.Errorf("address %q was taken", bad)
		}
	}
}

// Of two equal symbols, the one reported removed is the one that left its place in the file.
func TestReadReceiptPairsEqualSymbolsInFileOrder(t *testing.T) {
	const head = "package p\n\n"
	const same = "func init() { _ = 1 }\n"
	old := head + "func A() {}\n\n" + same + "\nfunc B() {}\n\n" + same
	got := receiptOf(t, files("p.go", old), files("p.go", head+"func B() {}\n\n"+same))
	var removed []int
	for _, r := range got.Regions {
		if r.Kind == change.ReceiptSymbol && strings.Contains(r.Addresses[0], "init") {
			removed = append(removed, r.Old[0].Start)
		}
	}
	if want := []int{strings.Index(old, same)}; !slices.Equal(removed, want) || len(got.Moved) != 0 {
		t.Errorf("removed at %v, want %v, moved %v", removed, want, got.Moved)
	}
}

// A region that changed beside the copies, and the blank lines between them, do not move the pairing.
func TestReadReceiptPairsEqualSymbolsBesideChangedText(t *testing.T) {
	defer change.AdmitReceiptLanguage("python")()
	const dup = "    def f():\n        pass\n"
	first := func(x string) string { return "def a():\n    y = " + x + "\n" + dup }
	gone := "def b():\n    z = 3\n" + dup
	const last = "v = 0\n"
	old := first("1") + gone + last
	got := receiptOf(t, files("p.py", old), files("p.py", first("2")+last))
	var removed []int
	for _, r := range got.Regions {
		if r.Kind == change.ReceiptSymbol {
			for _, s := range r.Old {
				removed = append(removed, s.Start)
			}
		}
	}
	if want := []int{strings.LastIndex(old, dup)}; !slices.Equal(removed, want) || len(got.Moved) != 0 {
		t.Errorf("removed at %v, want %v, moved %v", removed, want, got.Moved)
	}
}
