package extractor

import (
	"slices"
	"testing"
)

func TestModernTypeScriptReadsClean(t *testing.T) {
	ex, err := NewTSExtractor("typescript")
	if err != nil {
		t.Fatal(err)
	}
	read := func(path, src string) ([]string, []NodeFingerprint, int) {
		t.Helper()
		nodes, door, why, err := ex.ExtractDoor("s", path, []byte(src), DoorWant{Syntax: true, Fingerprints: true})
		if err != nil || why != "" {
			t.Fatal(err, why)
		}
		var names []string
		for _, n := range nodes {
			names = append(names, n.Name+" "+n.Signature)
		}
		return names, door.Fingerprints, door.Syntax.Count
	}
	for _, src := range []string{
		"export interface E<out T> { a(): T }\n",
		"export class A<in out T, const U = {}> {}\n",
		"export type F<in T> = (t: T) => void\n",
		"export type * from \"x\"\n",
		"export type * as N from \"x\"\n",
		"class A { using(using: string): this { return this } }\n",
		"const [a, using] = x\nif (using) a += using\n",
		"async function f() { await using r = g(); using s = g() }\n",
		"let a: import(\"x\").T<number>\n",
		"let a: readonly import(\"x\").T[] = []\n",
		"const v = sql<{ a: number }>`x ${y}`.as(\"o\")\n",
		"abstract class A { abstract override input: any }\n",
	} {
		for _, path := range []string{"a.ts", "a.tsx"} {
			if _, _, n := read(path, src); n != 0 {
				t.Errorf("%s %q: %d errors", path, src, n)
			}
		}
	}

	names, with, _ := read("a.ts", "export interface E<out T> { using(): T }\n")
	want := []string{"<module> ", "E ", "E.using using(): T"}
	if !slices.Equal(names, want) {
		t.Errorf("symbols %q, want %q", names, want)
	}
	_, without, _ := read("a.ts", "export interface E<    T> { using(): T }\n")
	if with[1].Signature == "" || with[1].Signature == without[1].Signature && with[1].Context == without[1].Context && with[1].Body == without[1].Body {
		t.Errorf("fingerprint does not see out: %+v", with[1])
	}

	// Words in text, and a name spelled like a modifier, stay.
	kept := "const s = \"interface E<out T>\" // export type * from\nconst t = `class A<in T>`\nclass B<out> { out: out }\n"
	if r, ok := RepairTypeScript([]byte(kept)); ok {
		t.Errorf("repaired %q", r.Text)
	}
	got := tsRepairTexts([]byte("interface E<out out> {}\n"))
	if !slices.EqualFunc(got, [][]byte{[]byte("interface E<    out> {}\n")}, slices.Equal) {
		t.Errorf("repair %q", got)
	}
}
