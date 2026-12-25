package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func typeScriptEntries(t *testing.T, before, after map[string]string) []string {
	t.Helper()
	oldDir, newDir := t.TempDir(), t.TempDir()
	writeReviewTree(t, oldDir, before)
	writeReviewTree(t, newDir, after)
	out, stderr, _ := runCmd(t, "review", oldDir, newDir)
	var rep view.ReviewDoc
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(stderr, err)
	}
	got := []string{}
	for _, f := range rep.Symbols.Files {
		for _, e := range f.Entries {
			kind := e.Kind
			if kind == "changed" && e.Before.SignatureFingerprint != e.After.SignatureFingerprint {
				kind = "signature"
			}
			got = append(got, f.Path+" "+kind+" "+e.Identity.Name)
		}
	}
	return got
}

func TestDeltaListsMovedTypeScriptFunction(t *testing.T) {
	moved := "export function f(a: string): string {\n  return a\n}\n"
	got := typeScriptEntries(t,
		map[string]string{"url.ts": moved + "export const k = 1\n", "path.ts": "export const p = 1\n"},
		map[string]string{"url.ts": "export const k = 1\n", "path.ts": "export const p = 1\n" + moved})
	if want := []string{"path.ts added f", "url.ts removed f"}; !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestReviewListsTypeScriptSignatureChanges(t *testing.T) {
	for _, c := range []struct {
		path, before, after string
		want                []string
	}{
		{"a.ts", "function f<T>(x: T): T { return x }\n", "function f<T, U>(x: T): T { return x }\n", []string{"a.ts signature f"}},
		{"a.tsx", "function f<T>(x: T) { return <a>{x}</a> }\n", "function f<T>(x?: T) { return <a>{x}</a> }\n", []string{"a.tsx signature f"}},
		{"a.ts", "function f(a: string): void\nfunction f(a: number): void\nfunction f(a: any) {}\n",
			"function f(a: string): void\nfunction f(a: bigint): void\nfunction f(a: any) {}\n", []string{"a.ts signature f"}},
		{"a.ts", "class C {\n  m<T>(a: T) { return a }\n}\n", "class C {\n  m<T extends object>(a: T) { return a }\n}\n",
			[]string{"a.ts changed C", "a.ts signature C.m"}},
		{"a.tsx", "const f = () => <a> x </a>\n", "const f = () => <a>x</a>\n", []string{"a.tsx changed f"}},
		{"a.ts", "function f() {\n  // one\n  return 1\n}\n", "function f() {\n\n  return 1 // two\n}\n", []string{}},
		{"a.ts", "function f(a: number) { return a }\n", "function f(a: number) { return\na }\n", []string{"a.ts changed f"}},
		{"a.ts", "function f() {}\n", "function f( {\n", []string{}},
	} {
		got := typeScriptEntries(t, map[string]string{c.path: c.before}, map[string]string{c.path: c.after})
		if !slices.Equal(got, c.want) {
			t.Errorf("%q -> %q: got %q want %q", c.before, c.after, got, c.want)
		}
	}
}

func TestDeltaTypeScriptSnapshotsShareTheNewPathsOwner(t *testing.T) {
	root := t.TempDir()
	writeReviewTree(t, root, map[string]string{"old.ts": "function f() { return 1 }\n", "new.ts": "function f() { return 2 }\n"})
	out, stderr, code := runCmd(t, "delta", "-root", root, "old.ts", "new.ts")
	var doc deltaReport
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 {
		t.Fatal(code, stderr, err)
	}
	if len(doc.Entries) != 1 || doc.Entries[0].Kind != "changed" || doc.Entries[0].Identity.Name != "f" {
		t.Fatalf("delta %+v %+v", doc.Entries, doc.Residuals)
	}
}
