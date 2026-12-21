package deps_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/internal/needrecord"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func recordFixture(i int) (fstest.MapFS, string) {
	provider := fmt.Sprintf("example.com/provider%d", i)
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s), Mode: 0644} }
	return fstest.MapFS{
		"go.mod":                     file("module example.com/consumer\n\ngo 1.27\nrequire " + provider + " v0.0.0\nreplace " + provider + " => ./lib\n"),
		"go.sum":                     file(""),
		"main.go":                    file("package main\nimport _ \"" + provider + "/direct\"\n"),
		"lib/go.mod":                 file("module " + provider + "\n\ngo 1.27\n"),
		"lib/direct/direct.go":       file("package direct\n"),
		"lib/back/back.go":           file("package back\n"),
		"lib/unused/unused.go":       file("package unused\n"),
		"lib/internal/nested/go.mod": file("module example.com/nested\n"),
		"lib/internal/nested/dep.go": file("package dep\n"),
	}, provider
}

func makePackageRecord(t *testing.T, fsys fstest.MapFS, provider, pathLine string) *deps.NeedsPackageRecordInput {
	t.Helper()
	digest, err := needrecord.Digest(context.Background(), fsys, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := needrecord.Record{
		SchemaVersion: 1, ProviderModule: provider, VendorMode: "strict", ToolchainVersion: "go1.27.4",
		GoEnv:       map[string]string{"GOFLAGS": "", "GOOS": "linux", "GOARCH": "amd64", "GOWORK": "off", "GOTOOLCHAIN": "local", "CGO_ENABLED": "1", "GOVERSION": "go1.27.4"},
		RootDigests: map[string]string{"consumer": digest},
		Modules:     []byte("# " + provider + " v0.0.0 => ./lib\n## explicit\n" + provider + "/" + pathLine + "\n"),
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return &deps.NeedsPackageRecordInput{Bytes: b}
}

func TestT189PreparerSelectsProviderForPinnedToolchain(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":          {Data: []byte("module example.com/root\ngo 1.27.5\nrequire example.com/provider v1.0.0\nreplace example.com/provider => ./provider\n")},
		"provider/go.mod": {Data: []byte("module example.com/provider\ngo 1.27.5\n")},
	}
	module, err := deps.NeedsModuleProvider(tree, "provider")
	if err != nil || module != "example.com/provider" {
		t.Fatalf("provider = %q, %v", module, err)
	}
}

func TestT189RecordKeepsEmbedFileWithoutPackageRow(t *testing.T) {
	tree, provider := recordFixture(1)
	tree["lib/direct/direct.go"] = &fstest.MapFile{Data: []byte("package direct\nimport _ \"embed\"\n//go:embed assets/data.txt\nvar data string\n")}
	tree["lib/direct/assets/data.txt"] = &fstest.MapFile{Data: []byte("fixture")}
	rec := makePackageRecord(t, tree, provider, "direct")
	report, err := deps.Needs(context.Background(), tree, deps.NeedsOptions{Provider: "lib", PackageRecord: rec})
	if err != nil || !report.Complete || !slices.ContainsFunc(report.Kept, func(file deps.NeedsKept) bool {
		return file.Path == "lib/direct/assets/data.txt"
	}) {
		t.Fatalf("report = %+v, %v", report, err)
	}
}

func TestT189RecordStoppers(t *testing.T) {
	type treatment func(fstest.MapFS, *deps.NeedsOptions)
	change := func(name string) treatment {
		return func(f fstest.MapFS, _ *deps.NeedsOptions) {
			f[name] = &fstest.MapFile{Data: append(slices.Clone(f[name].Data), '\n'), Mode: 0644}
		}
	}
	cases := []struct {
		name, want string
		apply      treatment
	}{
		{"consumer-source", needrecord.Stale, change("main.go")},
		{"provider-source", needrecord.Stale, change("lib/back/back.go")},
		{"root-module", needrecord.Stale, change("go.mod")},
		{"root-checksum", needrecord.Stale, change("go.sum")},
		{"nested-removed", needrecord.Stale, func(f fstest.MapFS, _ *deps.NeedsOptions) { delete(f, "lib/internal/nested/go.mod") }},
		{"wrong-provider", needrecord.Provider, func(_ fstest.MapFS, o *deps.NeedsOptions) {
			var r needrecord.Record
			_ = json.Unmarshal(o.PackageRecord.Bytes, &r)
			r.ProviderModule = "example.com/another"
			o.PackageRecord.Bytes, _ = json.Marshal(r)
		}},
		{"symlink", needrecord.Symlink, func(_ fstest.MapFS, o *deps.NeedsOptions) {
			o.PackageRecord = &deps.NeedsPackageRecordInput{Stopper: needrecord.Symlink}
		}},
		{"row-outside", needrecord.Outside, func(_ fstest.MapFS, o *deps.NeedsOptions) {
			var r needrecord.Record
			_ = json.Unmarshal(o.PackageRecord.Bytes, &r)
			r.Modules = []byte("# " + r.ProviderModule + " v0.0.0 => ./lib\n" + r.ProviderModule + "/../../escape\n")
			o.PackageRecord.Bytes, _ = json.Marshal(r)
		}},
		{"truncated", needrecord.Malformed, func(_ fstest.MapFS, o *deps.NeedsOptions) {
			o.PackageRecord.Bytes = o.PackageRecord.Bytes[:len(o.PackageRecord.Bytes)/2]
		}},
		{"directory-provider", needrecord.Inapplicable, func(_ fstest.MapFS, o *deps.NeedsOptions) { o.Provider = "lib/direct" }},
		{"tree-disagreement", needrecord.Disagreement, func(_ fstest.MapFS, _ *deps.NeedsOptions) {}},
		{"entry-unlisted", needrecord.Entry, func(_ fstest.MapFS, o *deps.NeedsOptions) { o.Entries = []string{"lib/unused"} }},
	}
	for _, c := range cases {
		for i := range 5 {
			t.Run(fmt.Sprintf("%s/%d", c.name, i), func(t *testing.T) {
				f, provider := recordFixture(i)
				row := "direct"
				if c.name == "tree-disagreement" {
					row = "back"
				}
				opt := deps.NeedsOptions{Provider: "lib", PackageRecord: makePackageRecord(t, f, provider, row)}
				if c.name == "directory-provider" {
					// An ordinary directory provider lives in the consumer itself.
					f["ordinary/file.go"] = &fstest.MapFile{Data: []byte("package ordinary\n")}
					opt.Provider = "ordinary"
				} else {
					c.apply(f, &opt)
				}
				got, err := deps.Needs(context.Background(), f, opt)
				if err != nil {
					t.Fatal(err)
				}
				if got.Complete || got.PackageRecord != nil || !slices.ContainsFunc(got.Stoppers, func(s deps.NeedsStopper) bool { return s.Cause == c.want }) {
					t.Fatalf("wanted %s incomplete, got %+v", c.want, got.Stoppers)
				}
			})
		}
	}
}

func TestT189RecordDoesNotSkipExistingStoppers(t *testing.T) {
	f, provider := recordFixture(1)
	f["main.go"] = &fstest.MapFile{Data: []byte("package main\nimport _ \"example.com/outside/pkg\"\n")}
	f["lib/back/native.c"] = &fstest.MapFile{Data: []byte("/* native */\n")}
	opt := deps.NeedsOptions{Provider: "lib", PackageRecord: makePackageRecord(t, f, provider, "back")}
	got, err := deps.Needs(context.Background(), f, opt)
	if err != nil {
		t.Fatal(err)
	}
	if got.Complete || !slices.ContainsFunc(got.Stoppers, func(s deps.NeedsStopper) bool { return s.Cause == deps.NeedsOutsideCompleteSet }) {
		t.Fatalf("native file stopper missing: %+v", got.Stoppers)
	}
	opt.PackageRecord = nil
	got, err = deps.Needs(context.Background(), f, opt)
	if err != nil || got.Complete || !slices.ContainsFunc(got.Stoppers, func(s deps.NeedsStopper) bool { return s.Cause == needrecord.Required }) {
		t.Fatalf("without record: %+v %v", got.Stoppers, err)
	}
}
