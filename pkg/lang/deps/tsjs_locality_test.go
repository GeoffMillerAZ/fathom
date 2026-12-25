package deps_test

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestTSRepositoryPackageIdentity(t *testing.T) {
	const operand = "@invented/locality"
	for _, tc := range []struct {
		name, manifest, config, member, target string
		complete                               bool
	}{
		{name: "uninstalled tracked package", member: `{"name":"@invented/locality","main":"index.js"}`},
		{name: "pin cannot override tracked identity", manifest: `{"dependencies":{"@invented/locality":"1.2.3"}}`, member: `{"name":"@invented/locality"}`},
		{name: "unknown workspace target", manifest: `{"workspaces":["packages/*"],"dependencies":{"@invented/locality":"1.2.3"}}`, member: `{"name":"@invented/locality","exports":"./missing.ts"}`},
		{name: "self without supported export", manifest: `{"name":"@invented/locality","dependencies":{"@invented/locality":"1.2.3"}}`},
		{name: "self export", manifest: `{"name":"@invented/locality","exports":"./entry.ts"}`, target: "entry.ts", complete: true},
		{name: "workspace existing alias", manifest: `{"workspaces":["packages/*"]}`, config: `{"compilerOptions":{"moduleResolution":"bundler","paths":{"@invented/locality":["./packages/member/entry.ts"]}}}`, member: `{"name":"@invented/locality"}`, target: "packages/member/entry.ts", complete: true},
		{name: "absent external control", manifest: `{"dependencies":{"@invented/locality":"1.2.3"}}`, target: "npm:@invented/locality", complete: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte("import {\n  value\n} from '" + operand + "';\n")
			tree := fstest.MapFS{"main.ts": {Data: src}}
			for name, content := range map[string]string{"package.json": tc.manifest, "tsconfig.json": tc.config, "packages/member/package.json": tc.member} {
				if content != "" {
					tree[name] = &fstest.MapFile{Data: []byte(content)}
				}
			}
			if tc.target != "" && tc.target != "npm:"+operand {
				tree[tc.target] = &fstest.MapFile{}
			}
			r := &deps.Reader{}
			got, err := r.ReadFile(t.Context(), tree, deps.Input{Path: "main.ts"}, src)
			if err != nil {
				t.Fatal(err)
			}
			if got.Complete != tc.complete {
				t.Errorf("complete = %v, want %v: %+v", got.Complete, tc.complete, got)
			}
			want := []string(nil)
			if tc.target != "" {
				want = []string{tc.target}
			}
			if !slices.Equal(tsjsTargets(got, deps.KindImport), want) {
				t.Errorf("imports = %v, want %v", tsjsTargets(got, deps.KindImport), want)
			}
			if !tc.complete && !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownUnresolvedAlias }) {
				t.Errorf("missing locality unknown: %+v", got.Unknowns)
			}
			batch, err := r.ReadFiles(t.Context(), tree, []deps.Input{{Path: "main.ts"}})
			if err != nil || len(batch) != 1 || !reflect.DeepEqual(got, batch[0]) {
				t.Fatalf("single/batch mismatch: %+v, %v", batch, err)
			}
			again, err := r.ReadFile(t.Context(), tree, deps.Input{Path: "main.ts"}, src)
			if err != nil || !reflect.DeepEqual(got, again) {
				t.Fatal("nondeterministic read")
			}
		})
	}
}

type tsLocalityFS struct {
	fstest.MapFS
	blocked       string
	cancel        context.CancelFunc
	manifestReads int
}

func (v *tsLocalityFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == v.blocked {
		return nil, fs.ErrPermission
	}
	if name == "packages" && v.cancel != nil {
		v.cancel()
	}
	return v.MapFS.ReadDir(name)
}

func (v *tsLocalityFS) Open(name string) (fs.File, error) {
	if name == v.blocked {
		return nil, fs.ErrPermission
	}
	if name == "packages" && v.cancel != nil {
		v.cancel()
	}
	if name == "packages/member/package.json" {
		v.manifestReads++
	}
	return v.MapFS.Open(name)
}

func TestTSRepositoryInventoryRefusal(t *testing.T) {
	for _, tc := range []struct{ name, blocked, manifest string }{
		{"unreadable directory", "packages", `{}`},
		{"unreadable manifest", "packages/member/package.json", `{}`},
		{"malformed manifest naming it", "", `{"name":"@invented/absent",`},
		{"malformed manifest with an escape", "", `{"name":"\u0040invented/absent",`},
		{"invalid name", "", `{"name":42}`},
		{"duplicate identity", "", `{"name":"@invented/absent","name":"@invented/other"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte("import '@invented/absent';")
			view := &tsLocalityFS{MapFS: fstest.MapFS{
				"main.ts":                      {Data: src},
				"package.json":                 {Data: []byte(`{"dependencies":{"@invented/absent":"1.2.3"}}`)},
				"packages/member/package.json": {Data: []byte(tc.manifest)},
			}, blocked: tc.blocked}
			got, err := (&deps.Reader{}).ReadFile(t.Context(), view, deps.Input{Path: "main.ts"}, src)
			if err != nil || got.Complete || len(tsjsTargets(got, deps.KindImport)) != 0 || len(got.Unknowns) == 0 {
				t.Fatalf("inventory refusal: %+v, %v", got, err)
			}
		})
	}
}

func TestTSRepositoryInventoryTolerated(t *testing.T) {
	for _, tc := range []struct{ name, manifest string }{
		{"malformed manifest without the name", `{"name":"@invented/other",`},
		// The escape makes an untrimmed manifest refuse, so this needs the trim.
		{"byte order mark", "\ufeff{\"name\":\"@invented/other\",\"description\":\"a\\nb\"}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte("import '@invented/absent';")
			tree := fstest.MapFS{
				"main.ts":                      {Data: src},
				"package.json":                 {Data: []byte(`{"dependencies":{"@invented/absent":"1.2.3"}}`)},
				"packages/member/package.json": {Data: []byte(tc.manifest)},
			}
			got, err := (&deps.Reader{}).ReadFile(t.Context(), tree, deps.Input{Path: "main.ts"}, src)
			if err != nil || !got.Complete || len(tsjsTargets(got, deps.KindImport)) != 1 {
				t.Fatalf("tolerated manifest: %+v, %v", got, err)
			}
		})
	}
}

func TestTSRepositoryInventoryBatchAndCancellation(t *testing.T) {
	src := []byte("import '@invented/absent'; import '@invented/other';")
	view := &tsLocalityFS{MapFS: fstest.MapFS{
		"a.ts": {Data: src}, "b.ts": {Data: src},
		"package.json":                 {Data: []byte(`{"dependencies":{"@invented/absent":"1.2.3","@invented/other":"2.3.4"}}`)},
		"packages/member/package.json": {Data: []byte(`{"name":"@invented/unrelated"}`)},
	}}
	r := &deps.Reader{}
	files, err := r.ReadFiles(t.Context(), view, []deps.Input{{Path: "b.ts"}, {Path: "a.ts"}})
	if err != nil || len(files) != 2 || !files[0].Complete || !files[1].Complete {
		t.Fatalf("batch: %+v, %v", files, err)
	}
	if view.manifestReads != 1 {
		t.Fatalf("inventory manifest read %d times, want once per batch", view.manifestReads)
	}
	// Inventory belongs to a call, never the Reader or the underlying FS identity.
	view.MapFS["packages/member/package.json"].Data = []byte(`{"name":"@invented/absent"}`)
	got, err := r.ReadFile(t.Context(), view, deps.Input{Path: "a.ts"}, src)
	if err != nil || got.Complete {
		t.Fatalf("stale batch cache: %+v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	view.cancel = cancel
	_, err = r.ReadFile(ctx, view, deps.Input{Path: "a.ts"}, src)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
	ctx, cancelBatch := context.WithCancel(t.Context())
	defer cancelBatch()
	view.cancel = cancelBatch
	prefix, err := r.ReadFiles(ctx, view, []deps.Input{{Path: "a.ts"}, {Path: "b.ts"}})
	if !errors.Is(err, context.Canceled) || len(prefix) != 0 {
		t.Fatalf("batch cancellation: %d completed files, %v", len(prefix), err)
	}
}

func TestTSRepositoryInventoryConcurrentCalls(t *testing.T) {
	r := &deps.Reader{}
	done := make(chan bool, 16)
	for n := range 16 {
		go func() {
			local := n%2 == 0
			identity := "@invented/unrelated"
			if local {
				identity = "@invented/target"
			}
			view := fstest.MapFS{
				"package.json":                 {Data: []byte(`{"dependencies":{"@invented/target":"1.2.3"}}`)},
				"packages/member/package.json": {Data: []byte(`{"name":"` + identity + `"}`)},
			}
			got, err := r.ReadFile(t.Context(), view, deps.Input{Path: "main.ts"}, []byte("import '@invented/target';"))
			done <- err == nil && got.Complete != local
		}()
	}
	for range 16 {
		if !<-done {
			t.Error("concurrent call reused another repository's locality proof")
		}
	}
}

func TestTSRepositoryInventoryConfined(t *testing.T) {
	for _, mode := range []fs.FileMode{fs.ModeSymlink, fs.ModeIrregular} {
		view := fstest.MapFS{
			"package.json": {Data: []byte(`{"dependencies":{"@invented/absent":"1.2.3"}}`)},
			// A linked manifest outside the tree cannot be read; a link of any
			// other name hides no tracked file.
			"hidden/package.json": {Mode: mode, Data: []byte("../outside")},
		}
		got, err := (&deps.Reader{}).ReadFile(t.Context(), view, deps.Input{Path: "main.ts"}, []byte("import '@invented/absent';"))
		if err != nil || got.Complete || len(tsjsTargets(got, deps.KindImport)) != 0 {
			t.Fatalf("uninspectable inventory entry: %+v, %v", got, err)
		}
	}
}

// LX-61: a JavaScript bare specifier reads external only under the same
// absence proof TypeScript uses. A workspace member named by the operand is
// same-tree code, never an npm package.
func TestJSRepositoryPackageIdentity(t *testing.T) {
	const operand = "@invented/locality"
	for _, tc := range []struct {
		name, manifest, member, src, target string
		pinned, complete                    bool
	}{
		{name: "workspace member by name", manifest: `{"workspaces":["packages/*"]}`, member: `{"name":"@invented/locality","main":"index.js"}`, src: "require('@invented/locality');"},
		{name: "workspace member esm", manifest: `{"workspaces":["packages/*"]}`, member: `{"name":"@invented/locality"}`, src: "import value from '@invented/locality';\n"},
		{name: "pin cannot override tracked identity", manifest: `{"workspaces":["packages/*"],"dependencies":{"@invented/locality":"1.2.3"}}`, member: `{"name":"@invented/locality"}`, src: "require('@invented/locality');"},
		{name: "workspace member subpath", manifest: `{"workspaces":["packages/*"]}`, member: `{"name":"@invented/locality"}`, src: "require('@invented/locality/sub');"},
		{name: "absent external pinned", manifest: `{"dependencies":{"@invented/locality":"1.2.3"}}`, member: `{"name":"@invented/unrelated"}`, src: "require('@invented/locality');", target: "npm:" + operand, pinned: true, complete: true},
		{name: "absent external unpinned", manifest: `{"workspaces":["packages/*"]}`, member: `{"name":"@invented/unrelated"}`, src: "require('@invented/locality');", target: "npm:" + operand},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.src)
			tree := fstest.MapFS{"main.js": {Data: src}, "packages/member/index.js": {}}
			for name, content := range map[string]string{"package.json": tc.manifest, "packages/member/package.json": tc.member} {
				if content != "" {
					tree[name] = &fstest.MapFile{Data: []byte(content)}
				}
			}
			r := &deps.Reader{}
			got, err := r.ReadFile(t.Context(), tree, deps.Input{Path: "main.js"}, src)
			if err != nil {
				t.Fatal(err)
			}
			if got.Complete != tc.complete {
				t.Errorf("complete = %v, want %v: %+v", got.Complete, tc.complete, got)
			}
			want := []string(nil)
			if tc.target != "" {
				want = []string{tc.target}
			}
			if !slices.Equal(tsjsTargets(got, deps.KindImport), want) {
				t.Errorf("imports = %v, want %v", tsjsTargets(got, deps.KindImport), want)
			}
			for _, e := range got.Edges {
				if e.Kind == deps.KindImport && e.Resolution == deps.ResolvedExternal && (e.Version != "") != tc.pinned {
					t.Errorf("external pin = %q, want pinned=%v", e.Version, tc.pinned)
				}
			}
			unpinned := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownExternalUnpinned })
			if unpinned != (tc.target != "" && !tc.pinned) {
				t.Errorf("external-unpinned = %v: %+v", unpinned, got.Unknowns)
			}
			if tc.target == "" && !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownUnresolvedAlias }) {
				t.Errorf("missing locality unknown: %+v", got.Unknowns)
			}
			// The JavaScript answer is whatever TypeScript's path gives today.
			ts := fstest.MapFS{}
			for name, file := range tree {
				ts[name] = file
			}
			ts["main.ts"] = &fstest.MapFile{Data: src}
			delete(ts, "main.js")
			tsGot, err := r.ReadFile(t.Context(), ts, deps.Input{Path: "main.ts"}, src)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(tsjsTargets(tsGot, deps.KindImport), want) || tsGot.Complete != got.Complete {
				t.Errorf("TypeScript parity: ts imports %v complete %v, js imports %v complete %v",
					tsjsTargets(tsGot, deps.KindImport), tsGot.Complete, want, got.Complete)
			}
		})
	}
}

// Each refusal names the proof's own code. The symlink and the path the view
// cannot carry are the two refusals behind the pinned-subject census.
func TestJSRepositoryInventoryRefusal(t *testing.T) {
	const pinned = `{"dependencies":{"@invented/absent":"1.2.3"}}`
	for _, tc := range []struct {
		name, src, blocked string
		extra              fstest.MapFS
		code               deps.UnknownCode
	}{
		{name: "unreadable directory", src: "require('@invented/absent');", blocked: "packages", code: deps.UnknownMissingConfig},
		{name: "tracked symlink", src: "require('@invented/absent');", code: deps.UnknownUnsupportedConstruct,
			extra: fstest.MapFS{"site/package.json": {Mode: fs.ModeSymlink, Data: []byte("../packages")}}},
		{name: "path the view cannot carry", src: "require('@invented/absent');", blocked: "tests/fixtures/control\u0085path", code: deps.UnknownUnsupportedConstruct,
			extra: fstest.MapFS{"tests/fixtures/control\u0085path/index.js": {}}},
		// Under bundler resolution a bare builtin name is a package name, so a
		// refused inventory leaves it unknown, as it does for TypeScript.
		{name: "bundler builtin name", src: "require('fs');", code: deps.UnknownUnsupportedConstruct,
			extra: fstest.MapFS{
				"jsconfig.json":     {Data: []byte(`{"compilerOptions":{"module":"esnext","moduleResolution":"bundler"}}`)},
				"site/package.json": {Mode: fs.ModeSymlink, Data: []byte("../packages")},
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.src)
			tree := fstest.MapFS{
				"main.js":                      {Data: src},
				"package.json":                 {Data: []byte(pinned)},
				"packages/member/package.json": {Data: []byte(`{}`)},
			}
			for name, file := range tc.extra {
				tree[name] = file
			}
			view := &tsLocalityFS{MapFS: tree, blocked: tc.blocked}
			got, err := (&deps.Reader{}).ReadFile(t.Context(), view, deps.Input{Path: "main.js"}, src)
			if err != nil || got.Complete || len(tsjsTargets(got, deps.KindImport)) != 0 {
				t.Fatalf("an unprovable absence must not read external: %+v, %v", got, err)
			}
			var codes []deps.UnknownCode
			for _, u := range got.Unknowns {
				codes = append(codes, u.Code)
			}
			if !slices.Equal(codes, []deps.UnknownCode{tc.code}) {
				t.Fatalf("unknowns = %v, want [%s]", codes, tc.code)
			}
		})
	}
}
