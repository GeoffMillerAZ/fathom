package deps_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoModuleAdditionalManifestRefusals(t *testing.T) {
	for _, fixture := range []struct {
		name, directive, diagnostic string
		code                        deps.UnknownCode
	}{
		{"inactive-godebug-key", "godebug multipartfiles=1", `unknown godebug "multipartfiles"`, deps.UnknownUnsupportedConstruct},
		{"replacement-path-major", "replace a.example/lib v1.0.0 => b.example/lib/v2 v1.0.0", "should be v2", deps.UnknownParseError},
		{"relative-tool-path", "tool ./bad", "malformed tool path", deps.UnknownParseError},
		{"toolchain-floor-above-oracle", "go 1.28", "requires go >= 1.28", deps.UnknownUnsupportedConstruct},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			manifest := goDirectiveManifest(fixture.directive)
			assertGoDirectiveNativeControl(t, manifest, goDirectiveLocalImport, nil, fixture.diagnostic)
			got := readGoDirective(t, manifest, goDirectiveLocalImport, nil)
			assertGoDirectiveUnknown(t, got, fixture.code, "go.mod")
		})
	}
	for _, fixture := range []struct{ name, directive string }{
		{"matching-major", "replace a.example/lib v1.0.0 => b.example/lib/v2 v2.0.0"},
		{"unused-dotless-replacement", "replace a.example/lib => corp/lib v1.0.0"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			manifest := goDirectiveManifest(fixture.directive)
			assertGoDirectiveNativeControl(t, manifest, goDirectiveLocalImport, nil, "")
			if got := readGoDirective(t, manifest, goDirectiveLocalImport, nil); !got.Complete {
				t.Fatalf("unused replacement suppressed local import: %+v", got.Unknowns)
			}
		})
	}
}

func TestGoModuleWrittenVersions(t *testing.T) {
	const (
		lookupUnavailable = "module lookup disabled by GOPROXY=off"
		pseudoVersion     = "v0.0.0-20251201000000-0123456789ab"
	)
	for _, fixture := range []struct{ name, directive, diagnostic string }{
		{"dotless-replacement-version-prefix", "replace a.example/lib => corp/lib v1", "missing dot in first path element"},
		{"replacement-version-prefix", "replace a.example/lib => b.example/lib v1", lookupUnavailable},
		{"replacement-source-version-prefix", "replace a.example/lib v1 => ./one", lookupUnavailable},
		{"required-version-prefix", "require a.example/lib v1", lookupUnavailable},
		{"excluded-version-prefix", "exclude a.example/lib v1", lookupUnavailable},
		{"retracted-version-prefix", "retract v1", lookupUnavailable},
		{"canonical-dotless-replacement", "replace a.example/lib => corp/lib v1.0.0", ""},
		{"canonical-pseudo-version", "require a.example/lib " + pseudoVersion, ""},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			manifest := goDirectiveManifest(fixture.directive)
			assertGoDirectiveNativeControl(t, manifest, goDirectiveLocalImport, nil, fixture.diagnostic)
			got := readGoDirective(t, manifest, goDirectiveLocalImport, nil)
			if fixture.diagnostic != "" {
				assertGoDirectiveUnknown(t, got, deps.UnknownUnresolvedAlias, "go.mod")
			} else if !got.Complete {
				t.Fatalf("canonical version suppressed independent local import: %+v", got.Unknowns)
			}
		})
	}
}

func TestGoModuleSelectedReplacementDestinations(t *testing.T) {
	const (
		a          = "require a.example/lib v1.0.0\n"
		b          = "require b.example/lib v1.0.0\n"
		sharedA    = "replace a.example/lib => ./shared\n"
		sharedB    = "replace b.example/lib => ./shared\n"
		versionedA = "replace a.example/lib v1.0.0 => ./one\n"
		distinctB  = "replace b.example/lib => ./two\n"
	)
	for _, fixture := range []struct {
		name, directives, diagnostic string
	}{
		{"shared-active-target", a + b + sharedA + sharedB, "used for two different module paths"},
		{"go-root-target", a + sharedA + "replace go => ./shared\n", "used for two different module paths"},
		{"toolchain-root-target", "toolchain go1.27.4\n" + a + sharedA + "replace toolchain => ./shared\n", "used for two different module paths"},
		{"inactive-toolchain-root", a + sharedA + "replace toolchain => ./shared\n", ""},
		{"inactive-target", a + sharedA + sharedB, ""},
		{"versioned-target-precedence", a + b + sharedA + versionedA + sharedB, ""},
		{"nonselected-version-target", "require a.example/lib v1.1.0\n" + b +
			"replace a.example/lib v1.0.0 => ./shared\nreplace a.example/lib v1.1.0 => ./one\n" + sharedB, ""},
		{"distinct-targets", a + b + versionedA + distinctB, ""},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			manifest := goDirectiveManifest(fixture.directives)
			extra := fstest.MapFS{
				"one/go.mod":    {Data: []byte("module a.example/lib\ngo 1.26\n")},
				"two/go.mod":    {Data: []byte("module b.example/lib\ngo 1.26\n")},
				"shared/go.mod": {Data: []byte("module example.org/replacement\ngo 1.26\n")},
			}
			assertGoDirectiveNativeControl(t, manifest, goDirectiveLocalImport, extra, fixture.diagnostic)
			got := readGoDirective(t, manifest, goDirectiveLocalImport, extra)
			if fixture.diagnostic != "" {
				assertGoDirectiveUnknown(t, got, deps.UnknownParseError, "go.mod")
			} else if !got.Complete {
				t.Fatalf("independent local import refused: %+v", got.Unknowns)
			}
		})
	}
}

func TestGoModulePotentialStandardLibraryCollision(t *testing.T) {
	for _, fixture := range []struct {
		name, manifest, operand, target, packageName string
	}{
		{"root-package", "module fmt\ngo 1.26\ngodebug panicnil=1\n", "fmt", "fmt.go", "fmt"},
		{"subpackage", "module net\ngo 1.26\nreplace other.example/library => ./unused\n", "net/http", "http/http.go", "http"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			extra := fstest.MapFS{fixture.target: {Data: []byte("package " + fixture.packageName + "\n")}}
			assertGoDirectiveNativeControl(t, fixture.manifest, fixture.operand, extra, "ambiguous import")
			got := readGoDirective(t, fixture.manifest, fixture.operand, extra)
			assertGoDirectiveUnknown(t, got, deps.UnknownUnresolvedAlias, fixture.operand)
			if slices.ContainsFunc(got.Edges, func(e deps.Edge) bool { return e.Kind == deps.KindImport }) {
				t.Fatalf("ambiguous import has a claimed provider: %+v", got.Edges)
			}
		})
	}
	manifest := goDirectiveManifest("godebug panicnil=1")
	assertGoDirectiveNativeControl(t, manifest, goDirectiveLocalImport, nil, "")
	if got := readGoDirective(t, manifest, goDirectiveLocalImport, nil); !got.Complete {
		t.Fatalf("dotted import refused: %+v", got.Unknowns)
	}
}

func assertGoDirectiveNativeControl(t *testing.T, manifest, operand string, extra fstest.MapFS, diagnostic string) {
	t.Helper()
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		return
	}
	root := t.TempDir()
	writeGoDirectiveTree(t, root, goDirectiveFixture(manifest, operand, extra))
	got, err := runGoDirectiveNative(t, root, "", "off", "list", "-deps", "-f", "{{.ImportPath}}", "./app")
	if diagnostic != "" {
		if err == nil || !strings.Contains(string(got), diagnostic) {
			t.Fatalf("native refusal did not match %q: %v\n%s", diagnostic, err, got)
		}
		return
	}
	if err != nil || !slices.Contains(strings.Fields(string(got)), operand) {
		t.Fatalf("native listing lacks the exact local import: %v\n%s", err, got)
	}
}
