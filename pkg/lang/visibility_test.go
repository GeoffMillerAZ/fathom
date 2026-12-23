package lang_test

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/build"
	"go/doc"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func readVisibility(t *testing.T, path string, src []byte) []lang.Symbol {
	t.Helper()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Extract(context.Background(), lang.File{Path: path, Src: src})
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return res.Symbols
}

// The hand labels are 50 files per language. "+" is public, "-" private and
// "?name:reason" unknown. Every symbol with a value is labelled.
func TestReadVisibilityAgreesWithNativeListings(t *testing.T) {
	for file, ext := range map[string]string{"go": ".go", "python": ".py", "typescript": ".ts", "java": ".java"} {
		t.Run(file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "visibility", file+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			cases := strings.Split(string(raw), "=== ")[1:]
			if len(cases) != 50 {
				t.Fatalf("%d hand-labelled files, want 50", len(cases))
			}
			for i, c := range cases {
				header, src, _ := strings.Cut(c, "\n")
				var got []string
				for _, s := range readVisibility(t, "f"+ext, []byte(src)) {
					switch s.Visibility {
					case lang.VisibilityPublic:
						got = append(got, "+"+s.Name)
					case lang.VisibilityPrivate:
						got = append(got, "-"+s.Name)
					case lang.VisibilityUnknown:
						got = append(got, "?"+s.Name+":"+s.VisibilityUnknown)
					}
				}
				want := strings.Fields(header)
				if strings.HasPrefix(want[0], "?") && strings.HasSuffix(want[0], ":syntax-error") {
					// A broken tree names what it can. Every name is unknown.
					if slices.ContainsFunc(got, func(g string) bool { return !strings.HasSuffix(g, ":syntax-error") }) {
						t.Errorf("case %d: got %v, want only syntax-error", i, got)
					}
					continue
				}
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("case %d: got %v, want %v\n%s", i, got, want, src)
				}
			}
		})
	}
	t.Run("go-doc", goDocOracle)
	t.Run("python-all", pythonOracle)
	t.Run("tsc", tscOracle)
}

// goDocOracle compares the exported names of standard library packages with
// go/doc, the listing behind `go doc`.
func goDocOracle(t *testing.T) {
	for _, pkg := range []string{"bufio", "context", "encoding/json", "errors", "go/token", "io", "net/url", "strings", "sync", "time"} {
		bp, err := build.Import(pkg, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		var got, want []string
		public := func(name string) bool { return token.IsExported(name) }
		for _, name := range bp.GoFiles {
			src, err := os.ReadFile(filepath.Join(bp.Dir, name))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range readVisibility(t, name, src) {
				if s.Visibility != lang.VisibilityPublic || s.Kind == "GoField" {
					continue
				}
				if s.Kind == "GoMethod" {
					if public(s.Package) {
						got = append(got, s.Package+"."+s.Name[strings.LastIndexByte(s.Name, '.')+1:])
					}
					continue
				}
				got = append(got, s.Name)
			}
		}
		files := parseGo(t, fset, bp.Dir, bp.GoFiles)
		d, err := doc.NewFromFiles(fset, files, pkg)
		if err != nil {
			t.Fatal(err)
		}
		values := func(vs []*doc.Value) {
			for _, v := range vs {
				for _, n := range v.Names {
					if public(n) {
						want = append(want, n)
					}
				}
			}
		}
		funcs := func(fs []*doc.Func) {
			for _, f := range fs {
				want = append(want, f.Name)
			}
		}
		values(d.Consts)
		values(d.Vars)
		funcs(d.Funcs)
		for _, ty := range d.Types {
			want = append(want, ty.Name)
			values(ty.Consts)
			values(ty.Vars)
			funcs(ty.Funcs)
			for _, m := range ty.Methods {
				if m.Level == 0 {
					want = append(want, ty.Name+"."+m.Name)
				}
			}
		}
		sameSet(t, pkg, got, want)
	}
}

func parseGo(t *testing.T, fset *token.FileSet, dir string, names []string) (out []*ast.File) {
	t.Helper()
	for _, name := range names {
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

func sameSet(t *testing.T, label string, got, want []string) {
	t.Helper()
	slices.Sort(got)
	slices.Sort(want)
	got, want = slices.Compact(got), slices.Compact(want)
	for _, n := range got {
		if !slices.Contains(want, n) {
			t.Errorf("%s: %s is public here and not in the native listing", label, n)
		}
	}
	for _, n := range want {
		if !slices.Contains(got, n) {
			t.Errorf("%s: %s is in the native listing and not public here", label, n)
		}
	}
}

// pythonListing applies the __all__ convention with CPython's own parser to
// each module's top-level definitions.
const pythonListing = `
import ast, importlib.util, json, sys
out = {}
for name in sys.argv[1:]:
    path = importlib.util.find_spec(name).origin
    tree = ast.parse(open(path, encoding="utf-8").read())
    defined, listed, computed = set(), None, False
    for node in tree.body:
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            defined.add(node.name)
        targets = node.targets if isinstance(node, ast.Assign) else [node.target] if isinstance(node, (ast.AnnAssign, ast.AugAssign)) else []
        for t in targets:
            if not isinstance(t, ast.Name):
                continue
            defined.add(t.id)
            if t.id == "__all__":
                try:
                    value = ast.literal_eval(node.value)
                    listed = set(value) | (listed or set() if isinstance(node, ast.AugAssign) else set())
                except ValueError:
                    computed = True
    for node in ast.walk(tree):
        if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute) and getattr(node.func.value, "id", "") == "__all__":
            computed = True
    public = [n for n in defined if (n in listed if listed is not None else not n.startswith("_") or n.startswith("__") and n.endswith("__"))]
    out[name] = {"path": path, "defined": sorted(defined), "public": sorted(public), "computed": computed}
print(json.dumps(out))
`

func pythonOracle(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	mods := []string{"argparse", "textwrap", "shlex", "fnmatch", "glob", "shutil", "tempfile", "difflib", "string", "heapq", "bisect", "contextlib", "functools", "dataclasses", "subprocess"}
	cmd := exec.Command(python, append([]string{"-I", "-c", pythonListing}, mods...)...)
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var listing map[string]struct {
		Path            string
		Defined, Public []string
		Computed        bool
	}
	if err := json.Unmarshal(raw, &listing); err != nil {
		t.Fatal(err)
	}
	compared := 0
	for _, mod := range mods {
		m := listing[mod]
		src, err := os.ReadFile(m.Path)
		if err != nil {
			t.Fatal(err)
		}
		var got, want, seen []string
		unknown, unparsed := 0, 0
		for _, s := range readVisibility(t, mod+".py", src) {
			// Only direct module statements are in the native listing.
			if !slices.Contains(m.Defined, s.Name) {
				continue
			}
			seen = append(seen, s.Name)
			switch s.Visibility {
			case lang.VisibilityPublic:
				got = append(got, s.Name)
			case lang.VisibilityUnknown:
				unknown++
				if s.VisibilityUnknown == "syntax-error" {
					unparsed++
				}
			}
		}
		// The installed Python may use syntax newer than the pinned grammar, such as the lazy imports of 3.15.
		// Every name of such a file must read unknown, and none is compared.
		if unparsed != 0 {
			if unparsed != len(seen) {
				t.Errorf("%s: a syntax error left %d of %d names with a value", mod, len(seen)-unparsed, len(seen))
			}
			t.Logf("%s: not compared, the grammar does not read this Python's syntax", mod)
			continue
		}
		if m.Computed {
			if len(got) != 0 {
				t.Errorf("%s: computed __all__ yet %v read public", mod, got)
			}
			continue
		}
		if unknown != 0 {
			t.Errorf("%s: %d unknown under a literal __all__", mod, unknown)
		}
		for _, n := range m.Public {
			if slices.Contains(seen, n) {
				want = append(want, n)
			}
		}
		compared += len(seen)
		sameSet(t, mod, got, want)
	}
	if compared < 100 {
		t.Errorf("only %d names compared", compared)
	}
}

// tsListing lists the names each emitted declaration file exports, read with
// TypeScript's own parser. A file that is no module exports no name here.
const tsListing = `
const ts = require(process.argv[1]);
const out = {};
for (const file of process.argv.slice(2)) {
  const source = ts.createSourceFile(file, ts.sys.readFile(file), ts.ScriptTarget.Latest, true);
  const names = [];
  const has = (node, kind) => (node.modifiers || []).some(m => m.kind === kind);
  const walk = (statements, all) => {
    for (const s of statements) {
      if (ts.isExportAssignment(s)) {
        if (ts.isIdentifier(s.expression)) names.push(s.expression.text);
      } else if (ts.isExportDeclaration(s)) {
        if (!s.moduleSpecifier && s.exportClause && ts.isNamedExports(s.exportClause))
          for (const e of s.exportClause.elements) names.push((e.propertyName || e.name).text);
      } else {
        const exported = all || has(s, ts.SyntaxKind.ExportKeyword);
        const declared = ts.isVariableStatement(s) ? s.declarationList.declarations : [s];
        if (exported) for (const d of declared) if (d.name && ts.isIdentifier(d.name)) names.push(d.name.text);
        let body = ts.isModuleDeclaration(s) && s.body;
        while (body && ts.isModuleDeclaration(body)) body = body.body;
        // An ambient namespace exports every member until it writes an export.
        if (body) walk(body.statements, !body.statements.some(b => ts.isExportDeclaration(b) || ts.isExportAssignment(b)));
      }
    }
  };
  if (ts.isExternalModule(source)) walk(source.statements, false);
  out[file] = names;
}
console.log(JSON.stringify(out));
`

// tscOracle compares top-level exported names with tsc's declaration emit.
// FATHOM_TSC names a typescript package's lib/tsc.js and FATHOM_TS_CORPUS a
// directory of TypeScript sources. Both are fetched outside the repository.
func tscOracle(t *testing.T) {
	tsc, corpus := os.Getenv("FATHOM_TSC"), os.Getenv("FATHOM_TS_CORPUS")
	if tsc == "" || corpus == "" {
		t.Skip("set FATHOM_TSC and FATHOM_TS_CORPUS to compare with tsc declaration emit")
	}
	var files []string
	err := filepath.WalkDir(corpus, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".ts") && !strings.HasSuffix(p, ".d.ts") {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	args := []string{tsc, "--declaration", "--emitDeclarationOnly", "--skipLibCheck", "--noResolve", "--target", "esnext",
		"--module", "esnext", "--rootDir", corpus, "--outDir", out}
	// tsc exits nonzero on unresolved imports and still emits.
	log, _ := exec.Command("node", append(args, files...)...).CombinedOutput()
	var emits []string
	for _, file := range files {
		rel, err := filepath.Rel(corpus, file)
		if err != nil {
			t.Fatal(err)
		}
		emit := filepath.Join(out, strings.TrimSuffix(rel, ".ts")+".d.ts")
		if _, err := os.Stat(emit); err != nil {
			t.Errorf("%s: tsc emitted no declarations", rel)
			continue
		}
		emits = append(emits, emit)
	}
	if len(emits) == 0 {
		t.Fatalf("tsc emitted nothing: %s", log)
	}
	api := filepath.Join(filepath.Dir(tsc), "typescript.js")
	raw, err := exec.Command("node", append([]string{"-e", tsListing, api}, emits...)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	var exported map[string][]string
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatal(err)
	}
	compared, names := 0, 0
	for _, file := range files {
		rel, err := filepath.Rel(corpus, file)
		if err != nil {
			t.Fatal(err)
		}
		emitted := filepath.Join(out, strings.TrimSuffix(rel, ".ts")+".d.ts")
		if _, ok := exported[emitted]; !ok {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var all, got []string
		for _, s := range readVisibility(t, "f.ts", src) {
			// A dotted name is a member, which the listing does not hold.
			if s.Visibility == "" || strings.Contains(s.Name, ".") {
				continue
			}
			all = append(all, s.Name)
			if s.Visibility == lang.VisibilityPublic {
				got = append(got, s.Name)
			}
		}
		// Every public source name stays in got. The emit also exports names
		// that are no symbol here, such as a re-exported import.
		want := slices.DeleteFunc(exported[emitted], func(n string) bool { return !slices.Contains(all, n) })
		compared, names = compared+1, names+len(want)
		sameSet(t, rel, got, want)
	}
	t.Logf("%d files, %d exported names compared", compared, names)
	if compared == 0 {
		t.Fatalf("tsc emitted nothing: %s", log)
	}
}
