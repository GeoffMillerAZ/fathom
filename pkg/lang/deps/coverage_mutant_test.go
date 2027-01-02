package deps

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// coverageSubject is one entry file and the files it reaches. Each cut line is one dependency arc, and a mutant
// is the subject with one of them removed.
type coverageSubject struct {
	entry, dialect string
	files          map[string]string
	cuts           []string
	// native lists the entry's arcs for every family with the language's own tool, never with this package. A
	// family the language has no construct for lists nothing.
	native func(t *testing.T, root, entry string) map[Kind][]string
}

var coverageSubjects = []coverageSubject{
	{
		entry: "main.go",
		files: map[string]string{
			"go.mod": "module example.test/m\n\ngo 1.22\n",
			"main.go": "package main\n\nimport (\n\t_ \"embed\"\n\t\"fmt\"\n\tlib \"example.test/m/lib\"\n" +
				"\t_ \"example.test/m/other\"\n)\n\n//go:embed a.txt\nvar a string\n\n//go:embed b.txt\nvar b string\n\n" +
				"func main() { fmt.Println(a, b, lib.X) }\n",
			"a.txt": "a", "b.txt": "b",
			"lib/lib.go": "package lib\n\nconst X = 1\n", "other/other.go": "package other\n",
		},
		cuts:   []string{"\t_ \"example.test/m/other\"\n", "//go:embed a.txt\n", "//go:embed b.txt\n"},
		native: goArcs,
	},
	{
		entry:   "main.c",
		dialect: "c",
		files: map[string]string{
			"main.c": "#include \"a.h\"\n#include \"b.h\"\nint main(void) { return 0; }\n",
			"a.h":    "int a;\n", "b.h": "int b;\n",
		},
		cuts:   []string{"#include \"a.h\"\n", "#include \"b.h\"\n"},
		native: cArcs,
	},
	{
		entry: "main.py",
		files: map[string]string{
			"main.py": "import os\nimport a\nfrom b import value\nif value:\n    import c\n\n" +
				"def late():\n    import d\n    pass\n",
			"a.py": "", "b.py": "value = 1\n", "c.py": "", "d.py": "",
		},
		cuts:   []string{"import os\n", "import a\n", "    import d\n"},
		native: pythonArcs,
	},
	{
		entry: "local.py",
		files: map[string]string{
			"local.py": "import a\nfrom b import value\nif value:\n    import c\n    pass\n",
			"a.py":     "", "b.py": "value = 1\n", "c.py": "",
		},
		cuts:   []string{"import a\n", "    import c\n"},
		native: pythonArcs,
	},
	{
		entry: "run.py",
		files: map[string]string{
			"run.py": "import subprocess\nsubprocess.run(['sh', 'one.sh'])\nsubprocess.run(['sh', 'two.sh'])\n",
			"one.sh": "", "two.sh": "",
		},
		cuts:   []string{"subprocess.run(['sh', 'one.sh'])\n", "subprocess.run(['sh', 'two.sh'])\n"},
		native: pythonArcs,
	},
	{
		entry: "main.js",
		files: map[string]string{
			"main.js": "const a = require('./a');\nconst b = require('./b.js');\nrequire('./c');\n",
			"a.js":    "", "b.js": "", "c.js": "",
		},
		cuts:   []string{"const a = require('./a');\n", "const b = require('./b.js');\n", "require('./c');\n"},
		native: nodeArcs,
	},
	moduleSubject("mjs"),
}

// The extended replay requires all the named compilers. These flat graphs
// have no transitive imports. Each additional compiler input is a direct arc.
func compilerSubjects() []coverageSubject {
	return []coverageSubject{
		moduleSubject("mts"),
		{
			entry: "src/lib.rs",
			files: map[string]string{
				"Cargo.toml": "[package]\nname = \"fixture\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
				"src/lib.rs": "mod a;\nmod b;\nmod c;\n",
				"src/a.rs":   "", "src/b.rs": "", "src/c.rs": "",
			},
			cuts:   []string{"mod a;\n", "mod b;\n", "mod c;\n"},
			native: rustModuleArcs,
		},
		{
			entry: "src/main/java/app/Main.java",
			files: map[string]string{
				"src/main/java/app/Main.java": "package app;\nimport lib.A;\nimport lib.B;\nimport lib.C;\npublic class Main {}\n",
				"src/main/java/lib/A.java":    "package lib; public class A {}\n",
				"src/main/java/lib/B.java":    "package lib; public class B {}\n",
				"src/main/java/lib/C.java":    "package lib; public class C {}\n",
			},
			cuts:   []string{"import lib.A;\n", "import lib.B;\n", "import lib.C;\n"},
			native: javaClassArcs,
		},
	}
}

func rustModuleArcs(t *testing.T, root, entry string) map[Kind][]string {
	t.Helper()
	nativeOutput(t, root, "rustc", "--edition=2021", "--crate-type=lib", "--emit=dep-info=deps.d", entry)
	out, err := os.ReadFile(filepath.Join(root, "deps.d"))
	if err != nil {
		t.Fatal(err)
	}
	line, _, _ := strings.Cut(string(out), "\n")
	_, files, ok := strings.Cut(line, ":")
	if !ok || !slices.Contains(strings.Fields(files), entry) {
		t.Fatalf("missing rustc dep-info: %q", line)
	}
	return map[Kind][]string{KindImport: slices.DeleteFunc(strings.Fields(files), func(p string) bool { return p == entry })}
}

func javaClassArcs(t *testing.T, root, entry string) map[Kind][]string {
	t.Helper()
	nativeOutput(t, root, "javac", "-proc:none", "-implicit:class", "-d", "classes", "-sourcepath", "src/main/java", entry)
	files, err := os.ReadDir(filepath.Join(root, "classes", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	var imports []string
	for _, f := range files {
		imports = append(imports, "src/main/java/lib/"+strings.TrimSuffix(f.Name(), ".class")+".java")
	}
	return map[Kind][]string{KindImport: imports}
}

// moduleSubject loads a flat graph of synthetic modules with Node. Each
// leaf reports its own URL, so the native list reflects the loaded files.
func moduleSubject(ext string) coverageSubject {
	entry := "main." + ext
	files := map[string]string{}
	var cuts []string
	for _, stem := range []string{"a", "b", "c"} {
		name := stem + "." + ext
		files[name] = "globalThis.loaded.push(import.meta.url);\n"
		cuts = append(cuts, "import './"+name+"';\n")
	}
	files[entry] = strings.Join(cuts, "")
	if ext == "mts" {
		files[entry] += "export type ID = number;\n"
	}
	return coverageSubject{entry: entry, files: files, cuts: cuts, native: func(t *testing.T, root, entry string) map[Kind][]string {
		return scriptArcs(t, root, "node", "--input-type=module", "-e", `
import {fileURLToPath} from 'node:url';
import {basename} from 'node:path';
globalThis.loaded = [];
await import('./' + process.argv[1]);
console.log(JSON.stringify({import: loaded.map(url => basename(fileURLToPath(url)))}));
`, entry)
	}}
}

func nativeOutput(t *testing.T, root string, argv ...string) []byte {
	t.Helper()
	if _, err := exec.LookPath(argv[0]); err != nil {
		if os.Getenv("FATHOM_COVERAGE_NATIVE") == "1" {
			t.Fatalf("LP2-13 requires %s: %v", argv[0], err)
		}
		t.Skipf("no %s for a native listing", argv[0])
	}
	cmd := exec.CommandContext(t.Context(), argv[0], argv[1:]...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOPROXY=off")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("native listing %s failed: %v\n%s", argv[0], err, stderr.String())
	}
	return out
}

func goArcs(t *testing.T, root, _ string) map[Kind][]string {
	t.Helper()
	var listed struct {
		Imports, EmbedFiles                                    []string
		CgoFiles, CFiles, HFiles, SFiles, SysoFiles, SwigFiles []string
		Module                                                 struct{ GoMod string }
	}
	fields := "-json=Imports,EmbedFiles,CgoFiles,CFiles,HFiles,SFiles,SysoFiles,SwigFiles,Module"
	if err := json.Unmarshal(nativeOutput(t, root, "go", "list", fields, "."), &listed); err != nil {
		t.Fatal(err)
	}
	imports := []string{}
	for _, p := range listed.Imports {
		if local, ok := strings.CutPrefix(p, "example.test/m/"); ok {
			imports = append(imports, local)
		} else {
			imports = append(imports, "ext:"+p)
		}
	}
	// go generate -n prints the commands the package's directives would run, and runs none.
	return map[Kind][]string{
		KindImport: imports, KindEmbed: listed.EmbedFiles, KindConfigRef: {filepath.Base(listed.Module.GoMod)},
		KindInclude:    slices.Concat(listed.CFiles, listed.HFiles),
		KindBuildInput: slices.Concat(listed.CgoFiles, listed.SFiles, listed.SysoFiles, listed.SwigFiles),
		KindExec:       strings.Fields(string(nativeOutput(t, root, "go", "generate", "-n", "."))),
	}
}

func cArcs(t *testing.T, root, entry string) map[Kind][]string {
	t.Helper()
	rule := strings.ReplaceAll(string(nativeOutput(t, root, "cc", "-MM", entry)), "\\\n", " ")
	_, listed, _ := strings.Cut(rule, ":")
	arcs := noArcs()
	arcs[KindInclude] = slices.DeleteFunc(strings.Fields(listed), func(p string) bool { return p == entry })
	return arcs
}

const pythonLister = `
import ast, importlib.util, json, os, runpy, sys
root = os.path.realpath(".")
sys.path.insert(0, root)
out = []
for node in ast.walk(ast.parse(open(sys.argv[1]).read())):
    names = [a.name for a in node.names] if isinstance(node, ast.Import) else []
    if isinstance(node, ast.ImportFrom):
        names = [node.module]
    for name in names:
        origin = importlib.util.find_spec(name).origin
        local = origin and origin.startswith(root + os.sep)
        out.append(os.path.relpath(origin, root) if local else "ext:" + name)
launched = []
def hook(event, args):
    if event == "subprocess.Popen":
        launched.extend(a for a in args[1][1:])
sys.addaudithook(hook)
runpy.run_path(sys.argv[1])
print(json.dumps({"import": out, "exec": launched}))
`

const nodeLister = `
const Module = require('module'), fs = require('fs'), path = require('path');
const root = fs.realpathSync('.'), entry = path.join(root, process.argv[1]), out = [];
const load = Module._load;
Module._load = function (request, parent) {
  if (parent && parent.filename === entry) {
    const to = Module._resolveFilename(request, parent);
    out.push(path.isAbsolute(to) ? path.relative(root, to) : 'ext:' + to.replace(/^node:/, ''));
  }
  return load.apply(this, arguments);
};
require(entry);
console.log(JSON.stringify({import: out, exec: out.filter((to) => to === 'ext:child_process')}));
`

// noArcs lists every family as empty, for a listing to fill.
func noArcs() map[Kind][]string {
	return map[Kind][]string{
		KindBuildInput: {}, KindConfigRef: {}, KindEmbed: {}, KindExec: {}, KindImport: {}, KindInclude: {},
	}
}

func scriptArcs(t *testing.T, root string, argv ...string) map[Kind][]string {
	t.Helper()
	arcs := noArcs()
	if err := json.Unmarshal(nativeOutput(t, root, argv...), &arcs); err != nil {
		t.Fatal(err)
	}
	return arcs
}

func pythonArcs(t *testing.T, root, entry string) map[Kind][]string {
	t.Helper()
	return scriptArcs(t, root, "python3", "-I", "-B", "-c", pythonLister, entry)
}

func nodeArcs(t *testing.T, root, entry string) map[Kind][]string {
	t.Helper()
	return scriptArcs(t, root, "node", "-e", nodeLister, entry)
}

// readArcs gives the reader's targets of one family in the native spelling. An outside-tree unknown names an
// arc the reader saw and did not resolve, and its ground lets the record stay vouched, so it counts as listed.
func readArcs(f FileDeps, kind Kind) []string {
	out := []string{}
	for _, e := range f.Edges {
		if e.Kind != kind {
			continue
		}
		switch e.Resolution {
		case ResolvedFile, ResolvedDirectory:
			out = append(out, e.To)
		default:
			_, name, _ := strings.Cut(e.To, ":")
			out = append(out, "ext:"+name)
		}
	}
	for _, u := range f.Unknowns {
		if kind == KindImport && u.Code == UnknownOutsideTree {
			out = append(out, "ext:"+u.Raw)
		}
	}
	return out
}

func arcSet(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return slices.Compact(out)
}

type coverageTally struct{ records, vouched, compared, direct, falseVouched int }

// Each mutant removes one arc. A vouched record is false when it does not list exactly what the native tool lists
// for the mutant. Every vouched record is compared. The tallies are pinned: they are the published reading of
// LP2-13 replay. Require at least 10 direct cuts with a non-empty native list.
func TestCoverageDeletionMutants(t *testing.T) {
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	tallies := map[coverage.Family]coverageTally{}
	mutants := 0
	subjects := coverageSubjects
	if os.Getenv("FATHOM_COVERAGE_NATIVE") == "1" {
		subjects = slices.Concat(subjects, compilerSubjects())
	}
	for _, s := range subjects {
		var original map[Kind][]string
		for i, cut := range append([]string{""}, s.cuts...) {
			files := maps.Clone(s.files)
			if strings.Count(files[s.entry], cut) != 1 && cut != "" {
				t.Fatalf("%s: cut %d does not name one arc", s.entry, i)
			}
			files[s.entry] = strings.Replace(files[s.entry], cut, "", 1)
			root, view := t.TempDir(), fstest.MapFS{}
			for name, body := range files {
				view[name] = &fstest.MapFile{Data: []byte(body)}
				full := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			native := s.native(t, root, s.entry)
			got, err := reader.ReadFiles(t.Context(), view, []Input{{Path: s.entry, Dialect: s.dialect}})
			if err != nil || len(got) != 1 {
				t.Fatalf("%s: read %d files: %v", s.entry, len(got), err)
			}
			if i == 0 {
				original = native
				continue
			}
			mutants++
			// Require one actual deletion, with no replacement or extra change.
			var removed Kind
			if len(native) != len(original) {
				t.Fatalf("%s: cut %d changed the set of listed families", s.entry, i)
			}
			for kind, list := range original {
				if _, ok := native[kind]; !ok {
					t.Fatalf("%s: cut %d lost the native %s listing", s.entry, i, kind)
				}
				before, after := arcSet(list), arcSet(native[kind])
				if slices.Equal(before, after) {
					continue
				}
				if removed != "" || len(before) != len(after)+1 || slices.ContainsFunc(after, func(x string) bool { return !slices.Contains(before, x) }) {
					t.Fatalf("%s: cut %d is not a single deletion: %v -> %v", s.entry, i, original, native)
				}
				removed = kind
			}
			if removed == "" {
				t.Fatalf("%s: cut %d leaves the native listing unchanged", s.entry, i)
			}
			for _, record := range ProjectFileCoverage(got[0]) {
				kind := Kind(record.Family)
				want, listed := native[kind]
				have := arcSet(readArcs(got[0], kind))
				match := slices.Equal(have, arcSet(want))
				if kind == removed {
					t.Logf("%s: cut %d removed %s, %s %v, targets agree=%t", s.entry, i, kind, record.State, record.Grounds, match)
					if kind == KindImport && !match {
						t.Errorf("%s: cut %d: read %q, native %q", s.entry, i, have, want)
					}
				}
				tally := tallies[record.Family]
				tally.records++
				if record.State == coverage.Vouched {
					tally.vouched++
					if !listed {
						t.Fatalf("%s: family %s has no native listing", s.entry, kind)
					}
					if len(want) > 0 {
						tally.compared++
						if kind == removed {
							tally.direct++
						}
					}
					if !match {
						tally.falseVouched++
						t.Logf("%s: cut %d, family %s: false vouched, read %q, native %q", s.entry, i, kind, have, want)
					}
				}
				tallies[record.Family] = tally
			}
		}
	}
	wantMutants := 18
	wantImports := coverageTally{records: 18, vouched: 16, compared: 16, direct: 12}
	if os.Getenv("FATHOM_COVERAGE_NATIVE") == "1" {
		wantMutants = 27
		wantImports = coverageTally{records: 27, vouched: 19, compared: 19, direct: 15}
	}
	if mutants != wantMutants || len(tallies) != len(coverageKinds) {
		t.Fatalf("read %d mutants, %d families", mutants, len(tallies))
	}
	for _, kind := range coverageKinds {
		c := tallies[coverage.Family(kind)]
		want := coverageTally{records: wantMutants}
		if kind == KindImport {
			want = wantImports
		}
		t.Logf("%s: %+v", kind, c)
		if c != want {
			t.Errorf("%s: reading changed: %+v, want %+v", kind, c, want)
		}
		if c.vouched > 0 && c.direct < 10 {
			t.Errorf("%s: vouched on %d direct deletions with non-empty comparisons, want 10", kind, c.direct)
		}
	}
}
