package view_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestReadScriptCallSitesClasses(t *testing.T) {
	got := readEnv(t, fstest.MapFS{
		"a.ts": {Data: []byte("process.env.A; process.env[`B`]; process.env[c]; process.env.X = 1; delete process.env.Y;\n" +
			"const {D: e, ...f} = process.env; import.meta.env.G;")},
		"b.js": {Data: []byte("function f(process) { return process.env.H }\nglobalThis.process.env.I")},
		"c.ts": {Data: []byte("process.env.J; const (")},
	})
	var seen []string
	for _, s := range got.Sites {
		seen = append(seen, s.Path+" "+s.Class+" "+s.Key)
	}
	want := []string{
		"a.ts literal A", "a.ts literal B", "a.ts computed ", "a.ts literal D", "a.ts whole ",
		"b.js unresolved ", "b.js unresolved ", "c.ts literal J",
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("got %q", seen)
	}
	if want := []view.TreeSkip{{Path: "c.ts", Reason: "syntax-error"}}; !reflect.DeepEqual(got.Skipped, want) {
		t.Fatalf("skipped %+v", got.Skipped)
	}
}

// The native record is what the TypeScript compiler's checker says of the fixtures. It is written
// by calibration/oracles/lang-library/lp2-54c/oracle.js.
func TestScriptCallKeysAgreeWithCompilerRecord(t *testing.T) {
	paths, err := filepath.Glob("testdata/callkeys/script/*")
	if err != nil {
		t.Fatal(err)
	}
	tree := fstest.MapFS{}
	for _, p := range paths {
		if filepath.Base(p) == "native.json" {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tree[filepath.Base(p)] = &fstest.MapFile{Data: src}
	}
	raw, err := os.ReadFile("testdata/callkeys/script/native.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []pyNativeSite
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	result, err := view.ReadCallKeys(context.Background(), tree, "env", view.TreeOptions{})
	if err != nil || len(result.Skipped) != 0 {
		t.Fatal(err, result.Skipped)
	}
	var got []pyNativeSite
	for _, s := range result.Sites {
		class := s.Class
		// The record has no notion of a name that is safe to print.
		if class == view.CallKeyWithheld {
			class = view.CallKeyLiteral
		}
		got = append(got, pyNativeSite{s.Path, s.Row, s.Range.StartByte, s.Range.EndByte, class, s.Key})
	}
	if len(want) < 50 || !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}
