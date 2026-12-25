package deps_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestTSConfigExtendsIsMerged(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	read := func(t *testing.T, repo fstest.MapFS, from, src string) (targets []string, unknowns []string) {
		t.Helper()
		got := readTSJSFixture(t, repo, from, "typescript", src, deps.TrustUnmeasured("typescript"))
		for _, u := range got.Unknowns {
			unknowns = append(unknowns, string(u.Code)+" "+u.Raw)
		}
		return tsjsTargets(got, deps.KindImport), unknowns
	}

	t.Run("chain", func(t *testing.T) {
		repo := fstest.MapFS{
			// Later entries win, the child wins per option, paths is replaced whole.
			"app/tsconfig.json": file(`{"extends":["../conf/first","../conf/second.json"],"compilerOptions":{"module":"esnext"}}`),
			"conf/first.json":   file(`{"compilerOptions":{"moduleResolution":"node10","paths":{"@first":["./first"]},"moduleDetection":"force"}}`),
			"conf/second.json":  file(`{"extends":"./base","compilerOptions":{"moduleResolution":"bundler"}}`),
			"conf/base.json":    file(`{"compilerOptions":{"paths":{"@lib/*":["../lib/*"],"@own":["${configDir}/own"]}}}`),
			"lib/a.ts":          file(""),
			"app/own.ts":        file(""),
			"conf/first.ts":     file(""),
		}
		targets, unknowns := read(t, repo, "app/main.ts", "import '@lib/a';\nimport '@own';")
		if !slices.Equal(targets, []string{"lib/a.ts", "app/own.ts"}) || len(unknowns) != 0 {
			t.Fatalf("targets %q unknowns %q", targets, unknowns)
		}
		got := readTSJSFixture(t, repo, "app/main.ts", "typescript", "import '@first';", deps.TrustUnmeasured("typescript"))
		if slices.Contains(tsjsTargets(got, deps.KindImport), "conf/first.ts") {
			t.Fatalf("replaced paths still read: %+v", got)
		}
		want := []string{"app/tsconfig.json", "conf/base.json", "conf/first.json", "conf/second.json"}
		inputs := tsjsTargets(got, deps.KindConfigRef)
		for _, name := range want {
			if !slices.Contains(inputs, name) {
				t.Errorf("input %s missing: %q", name, inputs)
			}
		}
	})

	t.Run("base url resolves from the file that states it", func(t *testing.T) {
		repo := fstest.MapFS{
			"tsconfig.json":    file(`{"extends":"./conf/base.json"}`),
			"conf/base.json":   file(`{"compilerOptions":{"baseUrl":"../src"}}`),
			"src/lib/thing.ts": file(""),
		}
		targets, unknowns := read(t, repo, "src/main.ts", "import 'lib/thing';")
		if !slices.Equal(targets, []string{"src/lib/thing.ts"}) || len(unknowns) != 0 {
			t.Fatalf("targets %q unknowns %q", targets, unknowns)
		}
	})

	t.Run("package parent in the tree", func(t *testing.T) {
		repo := fstest.MapFS{
			"package.json":               file(`{"workspaces":["packages/*"]}`),
			"packages/app/package.json":  file(`{"name":"app","devDependencies":{"@r/conf":"*","@r/x":"1.0.0"}}`),
			"packages/app/tsconfig.json": file(`{"extends":"@r/conf/base"}`),
			"packages/conf/package.json": file(`{"name":"@r/conf","version":"1.0.0"}`),
			"packages/conf/base.json":    file(`{"compilerOptions":{"paths":{"@t":["./t"]}}}`),
			"packages/conf/t.ts":         file(""),
		}
		targets, unknowns := read(t, repo, "packages/app/main.ts", "import '@t';")
		if !slices.Equal(targets, []string{"packages/conf/t.ts"}) || len(unknowns) != 0 {
			t.Fatalf("targets %q unknowns %q", targets, unknowns)
		}
	})

	for name, tc := range map[string]struct {
		extends, parent string
		extra           fstest.MapFS
	}{
		"package outside the tree": {extends: "@tsconfig/strictest/tsconfig.json", parent: "@tsconfig/strictest/tsconfig.json"},
		"missing parent":           {extends: "./gone", parent: "gone"},
		"parent outside the tree":  {extends: "../up.json", parent: "***"},
		"cycle": {extends: "./b.json", parent: "tsconfig.json",
			extra: fstest.MapFS{"b.json": file(`{"extends":"./tsconfig.json"}`)}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := fstest.MapFS{"tsconfig.json": file(`{"extends":"` + tc.extends + `"}`), "a.ts": file("")}
			for n, f := range tc.extra {
				repo[n] = f
			}
			targets, unknowns := read(t, repo, "main.ts", "import './a';\nimport 'left-pad';")
			want := "config-extends-unread " + tc.parent
			if !slices.Contains(unknowns, want) || !slices.Equal(targets, []string{"a.ts"}) ||
				!slices.ContainsFunc(unknowns, func(u string) bool { return strings.HasPrefix(u, "unresolved-alias") }) {
				t.Fatalf("targets %q unknowns %q, want %q", targets, unknowns, want)
			}
		})
	}

	// The name joins the conditions, in the order the package writes them.
	for options, want := range map[string]string{
		`"customConditions":["mine"]`:                                       "packages/p/mine.ts",
		`"resolvePackageJsonExports":true,"resolvePackageJsonImports":true`: "packages/p/main.ts",
	} {
		t.Run(want, func(t *testing.T) {
			repo := fstest.MapFS{
				"tsconfig.json":           file(`{"compilerOptions":{"moduleResolution":"bundler",` + options + `}}`),
				"package.json":            file(`{"name":"root","workspaces":["packages/*"],"dependencies":{"p":"workspace:*"}}`),
				"packages/p/package.json": file(`{"name":"p","exports":{".":{"mine":"./mine.ts","default":"./main.ts"}}}`),
				"packages/p/mine.ts":      file(""),
				"packages/p/main.ts":      file(""),
			}
			targets, unknowns := read(t, repo, "main.ts", "import type {T} from 'p';")
			if !slices.Equal(targets, []string{want}) || len(unknowns) != 0 {
				t.Fatalf("targets %q unknowns %q, want %q", targets, unknowns, want)
			}
		})
	}

	// JSON modules are on only where the compiler turns them on.
	for options, want := range map[string]bool{
		`{}`: false, `{"module":"commonjs"}`: false, `{"module":"es2020"}`: false,
		`{"module":"nodenext"}`: true, `{"moduleResolution":"bundler"}`: true, `{"module":"preserve"}`: true,
	} {
		t.Run("json "+options, func(t *testing.T) {
			repo := fstest.MapFS{"tsconfig.json": file(`{"compilerOptions":` + options + `}`), "d.json": file("{}")}
			targets, unknowns := read(t, repo, "main.ts", "import d from './d.json';")
			if slices.Equal(targets, []string{"d.json"}) != want || (len(unknowns) == 0) != want {
				t.Fatalf("targets %q unknowns %q, want read %v", targets, unknowns, want)
			}
		})
	}

	t.Run("references alone stop nothing", func(t *testing.T) {
		repo := fstest.MapFS{
			"tsconfig.json": file(`{"references":[{"path":"./lib"}]}`),
			"a.ts":          file(""),
		}
		targets, unknowns := read(t, repo, "main.ts", "import './a';\nimport './lib/dist/index';")
		if !slices.Equal(targets, []string{"a.ts"}) || !slices.Equal(unknowns, []string{"unresolved-alias ***"}) {
			t.Fatalf("targets %q unknowns %q", targets, unknowns)
		}
	})

	t.Run("an alias of a solution reference is not external", func(t *testing.T) {
		repo := fstest.MapFS{
			"tsconfig.json":     file(`{"files":[],"references":[{"path":"./tsconfig.app.json"}]}`),
			"tsconfig.app.json": file(`{"compilerOptions":{"paths":{"lib/*":["./src/*"]}}}`),
			"package.json":      file(`{"name":"s"}`),
		}
		targets, unknowns := read(t, repo, "src/main.ts", "import 'lib/a';")
		if len(targets) != 0 || !slices.Equal(unknowns, []string{"unresolved-alias lib/a"}) {
			t.Fatalf("targets %q unknowns %q", targets, unknowns)
		}
	})
}

// Each case is one project of a solution file. stops says the project resolves
// some name in another way than the solution file, so the file is not complete.
var tsjsSolutionCases = []struct {
	name, options string
	stops         bool
}{
	{"nothing", `{}`, false},
	{"the same way", `{"module":"esnext","moduleResolution":"bundler","moduleDetection":"force","strict":true}`, false},
	{"moduleSuffixes", `{"moduleSuffixes":[".ios",""]}`, true},
	{"rootDirs", `{"rootDirs":["src","gen"]}`, true},
	{"customConditions", `{"customConditions":["mine"]}`, true},
	{"typeRoots", `{"typeRoots":["./roots"]}`, true},
	{"package exports off", `{"resolvePackageJsonExports":false}`, true},
	{"package exports on", `{"module":"esnext","moduleResolution":"bundler","resolvePackageJsonExports":true,"resolvePackageJsonImports":true}`, false},
	{"nodenext", `{"module":"nodenext"}`, true},
	{"commonjs", `{"module":"commonjs","moduleResolution":"node10"}`, true},
}

func tsjsSolutionTree(options string) fstest.MapFS {
	return fstest.MapFS{
		"tsconfig.json":     {Data: []byte(`{"files":[],"references":[{"path":"./tsconfig.app.json"}]}`)},
		"tsconfig.app.json": {Data: []byte(`{"compilerOptions":` + options + `}`)},
		"a.ts":              {},
		"a.ios.ts":          {},
	}
}

func TestTSConfigSolutionProjectStops(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	for _, tc := range tsjsSolutionCases {
		t.Run(tc.name, func(t *testing.T) {
			got := readTSJSFixture(t, tsjsSolutionTree(tc.options), "main.ts", "typescript", "import './a';", deps.TrustUnmeasured("typescript"))
			stopped := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool {
				return u.Line == 0 && u.Code == deps.UnknownUnsupportedConstruct && u.Raw == "tsconfig.app.json"
			})
			if stopped != tc.stops || got.Complete == tc.stops {
				t.Fatalf("stops %v: %+v", tc.stops, got)
			}
		})
	}
}

// The pinned compiler says what the project of a solution file resolves. A file
// the reader reports complete has the same target. FATHOM_DEP_TSJS_TYPESCRIPT is
// the folder of the compiler package.
func TestTSConfigSolutionMatchesCompiler(t *testing.T) {
	compiler := os.Getenv("FATHOM_DEP_TSJS_TYPESCRIPT")
	if compiler == "" {
		t.Skip("set FATHOM_DEP_TSJS_TYPESCRIPT to request the pinned compiler")
	}
	deps.TSJSUseCandidateAdmissionForTest(t)
	const script = `const ts = require(process.argv[1]), path = require('path');
const file = path.join(process.argv[2], 'tsconfig.app.json');
const options = ts.parseJsonConfigFileContent(ts.readConfigFile(file, ts.sys.readFile).config, ts.sys, process.argv[2]).options;
const got = ts.resolveModuleName('./a', path.join(process.argv[2], 'main.ts'), options, ts.sys).resolvedModule;
process.stdout.write(got ? path.basename(got.resolvedFileName) : '');`
	for _, tc := range tsjsSolutionCases {
		t.Run(tc.name, func(t *testing.T) {
			tree, root := tsjsSolutionTree(tc.options), t.TempDir()
			for name, f := range tree {
				if err := os.WriteFile(filepath.Join(root, name), f.Data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := exec.CommandContext(t.Context(), "node", "-e", script, compiler, root).Output()
			if err != nil {
				t.Fatal(err)
			}
			got := readTSJSFixture(t, tree, "main.ts", "typescript", "import './a';", deps.TrustUnmeasured("typescript"))
			targets := tsjsTargets(got, deps.KindImport)
			t.Logf("compiler %q, reader %q, complete %v", want, targets, got.Complete)
			if got.Complete && !slices.Equal(targets, []string{string(want)}) {
				t.Fatalf("complete with %q, the compiler gives %q", targets, want)
			}
		})
	}
}
