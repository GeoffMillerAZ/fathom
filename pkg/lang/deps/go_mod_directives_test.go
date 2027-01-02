package deps_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

const goDirectiveModule = "module example.org/control\n"
const goDirectiveLocalImport = "example.org/control/lib"

func goDirectiveFixture(manifest, operand string, extra fstest.MapFS) fstest.MapFS {
	repo := fstest.MapFS{
		"go.mod":     {Data: []byte(manifest)},
		"app/app.go": {Data: []byte(fmt.Sprintf("package app\nimport _ %q\n", operand))},
		"lib/lib.go": {Data: []byte("package lib\n")},
	}
	for path, file := range extra {
		repo[path] = file
	}
	return repo
}

func readGoDirective(t *testing.T, manifest, operand string, extra fstest.MapFS) deps.FileDeps {
	t.Helper()
	repo := goDirectiveFixture(manifest, operand, extra)
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	read, err := reader.ReadFiles(t.Context(), repo, []deps.Input{{Path: "app/app.go", Dialect: "go"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(read) != 1 {
		t.Fatalf("got %d results, want one", len(read))
	}
	return read[0]
}

var goDirectivePassCases = []struct {
	name, directive string
}{
	{"go", "go 1.26"},
	{"toolchain", "toolchain go1.26.1"},
	{"godebug", "godebug panicnil=1"},
	{"godebug-default", "godebug default=go1.21"},
	{"godebug-runtime-block", "godebug (\n panicnil=1\n http2client=0\n)"},
	{"tool", "tool example.org/control/cmd/tool"},
	{"ignore", "ignore ./lib"},
	{"retract", "retract [v1.0.0, v1.0.1]"},
	{"comments", "// a leading comment\n// another comment"},
	{"require", "require other.example/library v1.0.0 // indirect"},
	{"replace", "replace other.example/library => ./replacement"},
	{"identical-replacement", "replace other.example/library => ./replacement\nreplace other.example/library => ./replacement"},
	{"distinct-replacement-versions", "replace other.example/library v1.0.0 => ./one\nreplace other.example/library v1.1.0 => ./two"},
	{"exclude", "exclude other.example/library v1.0.0"},
	{"exclude-main-release", "exclude example.org/control v1.0.0"},
	{"exclude-main-release-floor", "go 1.17\nexclude example.org/control v1.0.0"},
}

func goDirectiveManifest(directive string) string {
	if strings.HasPrefix(directive, "go ") {
		return goDirectiveModule + "\n" + directive + "\n"
	}
	return goDirectiveModule + "\ngo 1.26\n\n" + directive + "\n"
}

func TestGoModuleUnrelatedDirectivesPreserveLocalImport(t *testing.T) {
	for _, fixture := range goDirectivePassCases {
		t.Run(fixture.name, func(t *testing.T) {
			got := readGoDirective(t, goDirectiveManifest(fixture.directive), goDirectiveLocalImport, nil)
			if !got.Complete || len(got.Unknowns) != 0 {
				t.Fatalf("local import lost completeness: %+v", got.Unknowns)
			}
			if !slices.ContainsFunc(got.Edges, func(edge deps.Edge) bool {
				return edge.Kind == deps.KindImport && edge.Raw == goDirectiveLocalImport &&
					edge.Resolution == deps.ResolvedDirectory && edge.To == "lib"
			}) {
				t.Fatalf("local directory edge absent: %+v", got.Edges)
			}
		})
	}
}

func TestGoModuleNativeDirectiveControl(t *testing.T) {
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		t.Skip("opt-in Go native directive control")
	}
	for _, fixture := range goDirectivePassCases {
		t.Run(fixture.name, func(t *testing.T) {
			repo := goDirectiveFixture(goDirectiveManifest(fixture.directive), goDirectiveLocalImport, fstest.MapFS{
				"cmd/tool/main.go": {Data: []byte("package main\nfunc main() {}\n")},
			})
			root := t.TempDir()
			writeGoDirectiveTree(t, root, repo)
			got, err := runGoDirectiveNative(t, root, "", "off", "list", "-deps", "-f", "{{.ImportPath}}", "./app")
			if err != nil || !slices.Contains(strings.Fields(string(got)), goDirectiveLocalImport) {
				t.Fatalf("native listing lacks the exact local import: %v\n%s", err, got)
			}
		})
	}
}

func writeGoDirectiveTree(t *testing.T, root string, repo fstest.MapFS) {
	t.Helper()
	for name, file := range repo {
		dest := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, file.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func runGoDirectiveNative(t *testing.T, root, cache, proxy string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOENV=off", "GOTOOLCHAIN=local", "GOFLAGS=-mod=readonly -modcacherw",
		"GOWORK=off", "GOPROXY="+proxy, "GOSUMDB=off", "GOTELEMETRY=off",
		"GOPRIVATE=", "GONOPROXY=none", "GOVCS=*:off",
		"GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0")
	if cache != "" {
		cmd.Env = append(cmd.Env, "GOMODCACHE="+cache)
	}
	return cmd.CombinedOutput()
}

func TestGoModuleMalformedDirectivesRefuse(t *testing.T) {
	for _, fixture := range []struct {
		name, directive string
	}{
		{"go", "go not-a-version"},
		{"toolchain", "toolchain not-go"},
		{"godebug", "godebug invalid"},
		{"tool", "tool"},
		{"ignore", "ignore"},
		{"retract", "retract [v1.0.0]"},
		{"require", "require other.example/library"},
		{"replace", "replace other.example/library"},
		{"exclude", "exclude other.example/library"},
		{"block-comment", "/* unsupported go.mod comment */"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			got := readGoDirective(t, goDirectiveModule+"\n"+fixture.directive+"\n", goDirectiveLocalImport, nil)
			assertGoDirectiveUnknown(t, got, deps.UnknownParseError, "go.mod")
		})
	}
}

var goDirectiveInvalidCases = []struct {
	name, directive, diagnostic string
}{
	{"conflicting-replacements", "replace other.example/library => ./one\nreplace other.example/library => ./two", "conflicting replacements"},
	{"conflicting-versioned-replacements", "replace other.example/library v1.0.0 => ./one\nreplace other.example/library v1.0.0 => ./two", "conflicting replacements"},
	{"invalid-godebug-default", "godebug default=bogus", "value for default= must be goVERSION"},
	{"godebug-default-custom-suffix", "godebug default=go1.21-custom", "value for default= must be goVERSION"},
}

func TestGoModuleSemanticConfigRefusals(t *testing.T) {
	for _, fixture := range goDirectiveInvalidCases {
		t.Run(fixture.name, func(t *testing.T) {
			got := readGoDirective(t, goDirectiveManifest(fixture.directive), goDirectiveLocalImport, nil)
			assertGoDirectiveUnknown(t, got, deps.UnknownParseError, "go.mod")
		})
	}
	for _, directive := range []string{"godebug examplemisspelled=1", "godebug default=go1.99"} {
		t.Run(directive, func(t *testing.T) {
			got := readGoDirective(t, goDirectiveManifest(directive), goDirectiveLocalImport, nil)
			assertGoDirectiveUnknown(t, got, deps.UnknownUnsupportedConstruct, "go.mod")
		})
	}
}

func TestGoModuleNativeSemanticConfigRefusals(t *testing.T) {
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		t.Skip("opt-in Go native directive control")
	}
	for _, fixture := range goDirectiveInvalidCases {
		t.Run(fixture.name, func(t *testing.T) {
			root := t.TempDir()
			writeGoDirectiveTree(t, root, goDirectiveFixture(goDirectiveManifest(fixture.directive), goDirectiveLocalImport, nil))
			got, err := runGoDirectiveNative(t, root, "", "off", "list", "-deps", "./app")
			if err == nil || !strings.Contains(string(got), fixture.diagnostic) {
				t.Fatalf("native manifest needs to refuse with %q: %v\n%s", fixture.diagnostic, err, got)
			}
		})
	}
}

func TestGoModuleLegacyGraphRefusesLocalProviderClaim(t *testing.T) {
	const requirement = "require other.example/library v1.0.0\n"
	for _, version := range []string{"", "go 1.16\n"} {
		t.Run(version, func(t *testing.T) {
			manifest := goDirectiveModule + version + requirement
			got := readGoDirective(t, manifest, goDirectiveLocalImport, nil)
			assertGoDirectiveUnknown(t, got, deps.UnknownUnresolvedAlias, goDirectiveLocalImport)
			if slices.ContainsFunc(got.Edges, func(edge deps.Edge) bool { return edge.Kind == deps.KindImport }) {
				t.Fatalf("unexpected local provider claim: %+v", got.Edges)
			}
			external := "other.example/library/pkg"
			got = readGoDirective(t, manifest, external, nil)
			assertGoDirectiveUnknown(t, got, deps.UnknownExternalUnpinned, external)
			if len(got.Unknowns) != 1 {
				t.Fatalf("legacy ambiguity affected an already unpinned import: %+v", got.Unknowns)
			}
		})
		got := readGoDirective(t, goDirectiveModule+version, goDirectiveLocalImport, nil)
		if !got.Complete {
			t.Fatalf("legacy module without a graph lost completeness: %+v", got.Unknowns)
		}
	}
	got := readGoDirective(t, goDirectiveModule+"go 1.17\n"+requirement, goDirectiveLocalImport, nil)
	if !got.Complete {
		t.Fatalf("modern module lost completeness: %+v", got.Unknowns)
	}
}

func TestGoModuleNativeLegacyCompetingProvider(t *testing.T) {
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		t.Skip("opt-in Go native directive control")
	}
	const (
		driver  = "other.example/library"
		version = "v1.0.0"
		require = "require " + driver + " " + version + "\n"
	)
	proxy, cache, bootstrap := t.TempDir(), t.TempDir(), t.TempDir()
	addGoDirectiveRelease(t, proxy, module.Version{Path: driver, Version: version}, fstest.MapFS{
		"go.mod": {Data: []byte("module " + driver + "\ngo 1.16\nrequire " + goDirectiveLocalImport + " " + version + "\n")},
		"lib.go": {Data: []byte("package driver\n")},
	})
	addGoDirectiveRelease(t, proxy, module.Version{Path: goDirectiveLocalImport, Version: version}, fstest.MapFS{
		"go.mod": {Data: []byte("module " + goDirectiveLocalImport + "\ngo 1.16\n")},
		"lib.go": {Data: []byte("package lib\n")},
	})
	writeGoDirectiveTree(t, bootstrap, fstest.MapFS{"go.mod": {Data: []byte("module example.org/prefill\ngo 1.26\n")}})
	proxyURL := (&url.URL{Scheme: "file", Path: proxy}).String()
	download, err := runGoDirectiveNative(t, bootstrap, cache, proxyURL, "mod", "download", "-json",
		driver+"@"+version, goDirectiveLocalImport+"@"+version)
	if err != nil {
		t.Fatalf("synthetic file proxy download failed: %v\n%s", err, download)
	}
	var sums strings.Builder
	decoder := json.NewDecoder(bytes.NewReader(download))
	for i := 0; i < 2; i++ {
		var row struct{ Path, Version, Sum, GoModSum string }
		if err := decoder.Decode(&row); err != nil || row.Sum == "" || row.GoModSum == "" {
			t.Fatalf("expected synthetic module checksums: %v\n%s", err, download)
		}
		fmt.Fprintf(&sums, "%s %s %s\n%s %s/go.mod %s\n", row.Path, row.Version, row.Sum, row.Path, row.Version, row.GoModSum)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		t.Fatalf("unexpected synthetic cache entry: %v\n%s", err, download)
	}
	for _, fixture := range []struct {
		name, goLine, requirement string
		ambiguous                 bool
	}{
		{"implicit legacy", "", require, true},
		{"explicit legacy", "go 1.16\n", require, true},
		{"legacy with no requirements", "go 1.16\n", "", false},
		{"modern local import", "go 1.26\n", require, false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			manifest := goDirectiveModule + fixture.goLine + fixture.requirement
			extra := fstest.MapFS{"go.sum": {Data: []byte(sums.String())}}
			root := t.TempDir()
			writeGoDirectiveTree(t, root, goDirectiveFixture(manifest, goDirectiveLocalImport, extra))
			native, err := runGoDirectiveNative(t, root, cache, "off", "list", "-deps", "-f", "{{.ImportPath}}", "./app")
			if fixture.ambiguous {
				if err == nil || !strings.Contains(string(native), "ambiguous import") {
					t.Fatalf("expected native competing provider: %v\n%s", err, native)
				}
				assertGoDirectiveUnknown(t, readGoDirective(t, manifest, goDirectiveLocalImport, extra), deps.UnknownUnresolvedAlias, goDirectiveLocalImport)
				return
			}
			if err != nil || !slices.Contains(strings.Fields(string(native)), goDirectiveLocalImport) {
				t.Fatalf("expected native local import: %v\n%s", err, native)
			}
			if got := readGoDirective(t, manifest, goDirectiveLocalImport, extra); !got.Complete {
				t.Fatalf("reader lost native local import: %+v", got.Unknowns)
			}
		})
	}
}

func addGoDirectiveRelease(t *testing.T, proxy string, release module.Version, tree fstest.MapFS) {
	t.Helper()
	root := t.TempDir()
	writeGoDirectiveTree(t, root, tree)
	key := release.Path + "/@v/" + release.Version
	writeGoDirectiveTree(t, proxy, fstest.MapFS{
		key + ".mod":  tree["go.mod"],
		key + ".info": {Data: []byte(fmt.Sprintf(`{"Version":%q,"Time":"2025-01-01T00:00:00Z"}`, release.Version))},
	})
	archive, err := os.Create(filepath.Join(proxy, filepath.FromSlash(key+".zip")))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if err := zip.CreateFromDir(archive, release, root); err != nil {
		t.Fatal(err)
	}
}

func TestGoModuleDirectiveRefusalsAreScoped(t *testing.T) {
	for _, fixture := range []struct {
		name, directives, operand, raw string
		code                           deps.UnknownCode
	}{
		{"require-unpinned", "go 1.26\nrequire other.example/library v1.0.0", "other.example/library/p", "other.example/library/p", deps.UnknownExternalUnpinned},
		{"require-overlaps-local", "require example.org/control/lib v1.0.0", goDirectiveLocalImport, goDirectiveLocalImport, deps.UnknownUnresolvedAlias},
		{"replace-module", "replace other.example/library => ./replacement", "other.example/library/p", "other.example/library/p", deps.UnknownUnresolvedAlias},
		{"replace-ancestor", "require other.example/library v1.0.0\nreplace other.example/library/overridden => ./replacement", "other.example/library/sibling", "other.example/library/sibling", deps.UnknownUnresolvedAlias},
		{"replace-component-boundary", "replace other.example/library => ./replacement", "other.example/libraryish/p", "other.example/libraryish/p", deps.UnknownExternalUnpinned},
		{"exclude-main-ancestor", "go 1.23\nexclude example.org/control v1.0.0\nrequire example.org v1.0.0", "example.org/sibling", "example.org/sibling", deps.UnknownUnresolvedAlias},
		{"exclude-main-overlap", "go 1.23\nexclude example.org/control v1.0.0\nrequire example.org/control/lib v1.0.0", goDirectiveLocalImport, goDirectiveLocalImport, deps.UnknownUnresolvedAlias},
		{"exclude-main-with-replace", "go 1.23\nexclude example.org/control v1.0.0\nreplace example.org/control/lib => ./replacement", goDirectiveLocalImport, goDirectiveLocalImport, deps.UnknownUnresolvedAlias},
		{"exclude-main-legacy", "go 1.16\nrequire other.example/library v1.0.0\nexclude example.org/control v1.0.0", goDirectiveLocalImport, goDirectiveLocalImport, deps.UnknownUnresolvedAlias},
		{"exclude-module", "exclude other.example/library v1.0.0", "other.example/library/p", "other.example/library/p", deps.UnknownUnresolvedAlias},
		{"exclude-ancestor", "require other.example/library v1.0.0\nexclude other.example/library/overridden v1.0.0", "other.example/library/sibling", "other.example/library/sibling", deps.UnknownUnresolvedAlias},
		{"unknown-verb", "future other.example/library", goDirectiveLocalImport, "go.mod", deps.UnknownUnsupportedConstruct},
		{"unknown-block", "future (\nother.example/library\n)", goDirectiveLocalImport, "go.mod", deps.UnknownUnsupportedConstruct},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			got := readGoDirective(t, goDirectiveModule+"\n"+fixture.directives+"\n", fixture.operand, nil)
			assertGoDirectiveUnknown(t, got, fixture.code, fixture.raw)
			if slices.ContainsFunc(got.Edges, func(edge deps.Edge) bool {
				return edge.Kind == deps.KindImport && edge.Raw == fixture.operand && edge.Resolution == deps.ResolvedDirectory
			}) {
				t.Fatalf("unexpected local binding for %s: %+v", fixture.operand, got.Edges)
			}
			if fixture.raw != "go.mod" && slices.ContainsFunc(got.Unknowns, func(unknown deps.Unknown) bool {
				return unknown.Raw == "go.mod"
			}) {
				t.Fatalf("unexpected whole-module unknown: %+v", got.Unknowns)
			}
		})
	}
}

func TestGoModuleLocalReplacementIsLeftUnresolved(t *testing.T) {
	const operand = "other.example/library/p"
	got := readGoDirective(t,
		goDirectiveModule+"go 1.26\nrequire other.example/library v1.0.0\nreplace other.example/library => ./replacement\n",
		operand, fstest.MapFS{
			"app/app.go":           {Data: []byte("package app\nimport _ \"example.org/control/lib\"\nimport _ \"other.example/library/p\"\n")},
			"replacement/go.mod":   {Data: []byte("module other.example/library\ngo 1.26\n")},
			"replacement/p/pkg.go": {Data: []byte("package p\n")},
		})
	assertGoDirectiveUnknown(t, got, deps.UnknownUnresolvedAlias, operand)
	body, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/go-module-local-replacement.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(body, '\n'), golden) {
		t.Fatalf("mixed-import evidence differs from golden:\n%s", body)
	}
}

func TestGoModuleWorkspaceVendorAndNestedBoundariesStillRefuse(t *testing.T) {
	for _, fixture := range []struct {
		name, path, data, raw string
		code                  deps.UnknownCode
	}{
		{"workspace", "go.work", "go 1.26\nuse .\nreplace example.org/other => ./other\n", "go.work", deps.UnknownUnsupportedConstruct},
		{"vendor", "vendor/modules.txt", "", "vendor", deps.UnknownUnsupportedConstruct},
		{"nested", "lib/go.mod", "module example.org/other\n", goDirectiveLocalImport, deps.UnknownUnresolvedAlias},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			got := readGoDirective(t, goDirectiveModule, goDirectiveLocalImport,
				fstest.MapFS{fixture.path: {Data: []byte(fixture.data)}})
			assertGoDirectiveUnknown(t, got, fixture.code, fixture.raw)
			if slices.ContainsFunc(got.Edges, func(edge deps.Edge) bool { return edge.Kind == deps.KindImport }) {
				t.Fatalf("unexpected import through ambiguous context: %+v", got.Edges)
			}
		})
	}
}

func assertGoDirectiveUnknown(t *testing.T, got deps.FileDeps, code deps.UnknownCode, raw string) {
	t.Helper()
	if got.Complete || !slices.ContainsFunc(got.Unknowns, func(unknown deps.Unknown) bool {
		return unknown.Code == code && unknown.Raw == raw
	}) {
		t.Fatalf("want incomplete with %s for %q, got complete=%t %+v", code, raw, got.Complete, got.Unknowns)
	}
}
