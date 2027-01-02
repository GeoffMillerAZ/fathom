package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/encoding/jsonschema"
	_ "modernc.org/sqlite"
)

// HLP-4: the agent cookbook (docs/use-cases/library-agent-cookbook.md) and the tool definitions
// (examples/lang/agenttools/tools.json) are executed, not trusted. TestAgentCookbook builds the fathom-lang
// binary, makes a small tree (Go, Python and TypeScript files, a boundary rule file, a git repository with an
// uncommitted change), extracts the exact command text of every recipe and every tool definition from the
// committed files, runs it, and validates the output against the binary's own `schema` output wherever a schema
// exists. A recipe or tool that is missing from either side, stops running or whose output stops validating fails.
// SQL recipes run through the SQLite driver already in go.mod. Nothing here needs a tool the test does not run:
// sh, git, xargs and awk are the tools the recipes name, and the test runs each of them.

// schemaChecker compiles a JSON Schema (draft 2020-12) with the CUE module pinned in go.mod and returns a
// function that checks one JSON document against it.
func schemaChecker(t *testing.T, name string, src []byte) func(doc []byte) error {
	t.Helper()
	ctx := cuecontext.New()
	sv := ctx.CompileBytes(src)
	if err := sv.Err(); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	f, err := jsonschema.Extract(sv, &jsonschema.Config{})
	if err != nil {
		t.Fatalf("%s: the pinned CUE cannot read the schema: %v", name, err)
	}
	schema := ctx.BuildFile(f)
	if err := schema.Err(); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return func(doc []byte) error {
		dv := ctx.CompileBytes(doc)
		if err := dv.Err(); err != nil {
			return err
		}
		return schema.Unify(dv).Validate(cue.Concrete(true))
	}
}

var cookbookDoc = filepath.Join("..", "..", "docs", "use-cases", "library-agent-cookbook.md")
var cookbookTools = filepath.Join("..", "..", "examples", "lang", "agenttools", "tools.json")

// cookbookFence matches the opening line of a recipe block: ```sh recipe=NAME or ```sql recipe=NAME.
var cookbookFence = regexp.MustCompile("^```(sh|sql) recipe=([a-z0-9-]+)$")

// parseCookbook returns the body of every recipe block, by name, from the committed guide.
func parseCookbook(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(cookbookDoc)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	var name string
	var body []string
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case name == "":
			if m := cookbookFence.FindStringSubmatch(line); m != nil {
				name, body = m[2], nil
			}
		case line == "```":
			if _, dup := out[name]; dup {
				t.Fatalf("recipe %q appears twice in the cookbook", name)
			}
			out[name] = strings.Join(body, "\n") + "\n"
			name = ""
		default:
			body = append(body, line)
		}
	}
	if name != "" {
		t.Fatalf("recipe %q has no closing fence", name)
	}
	return out
}

// sampleFence matches the opening line of a displayed sample: ```text sample=NAME (the block is the exact output)
// or ```json sample-elided=NAME (the block is the output with "..." standing for what it leaves out).
var sampleFence = regexp.MustCompile("^```(text|json) (sample|sample-elided)=([a-z0-9-]+)$")

type sampleBlock struct {
	elided bool
	body   string
}

// parseSamples returns every displayed sample block of the guide, by name.
func parseSamples(t *testing.T) map[string]sampleBlock {
	t.Helper()
	b, err := os.ReadFile(cookbookDoc)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]sampleBlock{}
	var name string
	var cur sampleBlock
	var body []string
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case name == "":
			if m := sampleFence.FindStringSubmatch(line); m != nil {
				name, cur, body = m[3], sampleBlock{elided: m[2] == "sample-elided"}, nil
			}
		case line == "```":
			cur.body = strings.Join(body, "\n") + "\n"
			out[name] = cur
			name = ""
		default:
			body = append(body, line)
		}
	}
	return out
}

var anySpace = regexp.MustCompile(`\s+`)

// checkSample fails when a displayed sample is not what the recipe printed. An exact sample must equal the output
// byte for byte. An elided sample must be the output with parts left out: ignoring white space, each piece between
// the "..." marks occurs in the output, in order.
func checkSample(t *testing.T, name string, sb sampleBlock, actual string) {
	t.Helper()
	if !sb.elided {
		if sb.body != actual {
			t.Errorf("sample %q differs from the recipe output:\n--- sample ---\n%s--- output ---\n%s", name, sb.body, actual)
		}
		return
	}
	hay := anySpace.ReplaceAllString(actual, "")
	for _, piece := range strings.Split(sb.body, "...") {
		piece = anySpace.ReplaceAllString(piece, "")
		i := strings.Index(hay, piece)
		if i < 0 {
			t.Errorf("sample %q: piece %q is not in the recipe output (in order):\n%s", name, piece, actual)
			return
		}
		hay = hay[i+len(piece):]
	}
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
	Command     []string       `json:"command"`
	Output      struct {
		Format string `json:"format"`
		Schema string `json:"schema"`
	} `json:"output"`
	ExitCodes    map[string]string `json:"exit_codes"`
	ExampleInput map[string]any    `json:"example_input"`
}

type toolsFile struct {
	SchemaVersion int       `json:"schema_version"`
	Provisional   bool      `json:"provisional"`
	Description   string    `json:"description"`
	Tools         []toolDef `json:"tools"`
}

func parseTools(t *testing.T) toolsFile {
	t.Helper()
	b, err := os.ReadFile(cookbookTools)
	if err != nil {
		t.Fatal(err)
	}
	var tf toolsFile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tf); err != nil {
		t.Fatalf("tools.json: %v", err)
	}
	return tf
}

var placeholder = regexp.MustCompile(`^\{([a-z_]+)\}$`)

// expandCommand fills a command template. An element that is exactly {name} becomes the parameter: one argument for
// a string, one argument per item for an array. No other substitution exists, so a value is never parsed by a shell.
func expandCommand(t *testing.T, tpl []string, in map[string]any) []string {
	t.Helper()
	var argv []string
	for _, el := range tpl {
		m := placeholder.FindStringSubmatch(el)
		if m == nil {
			argv = append(argv, el)
			continue
		}
		switch v := in[m[1]].(type) {
		case string:
			argv = append(argv, v)
		case []any:
			for _, item := range v {
				s, ok := item.(string)
				if !ok {
					t.Fatalf("parameter %q has a non-string item %v", m[1], item)
				}
				argv = append(argv, s)
			}
		default:
			t.Fatalf("placeholder {%s} has no string or array value in the input (%v)", m[1], in)
		}
	}
	return argv
}

// cookbookTree writes the small tree every recipe and tool runs against, makes it a git repository, commits it and
// then changes it without committing, so recipe 3 has a diff to read.
func cookbookTree(t *testing.T) string {
	t.Helper()
	root, write, _ := cookbookBase(t)
	// The change: one line edited in A, a line added in B, one edited in Greeter.hello, and a comment line removed
	// from util.py (a hunk with no new lines).
	write("pkg/a.go", "package pkg\n\nimport \"fmt\"\n\ntype T struct{}\n\nfunc A() {\n\tB()\n\tfmt.Println(\"a\")\n}\n\nfunc B() {\n\tfmt.Println(\"b\")\n}\n")
	write("app.py", "import os\nfrom util import helper\n\nclass Greeter:\n    def hello(self, name):\n        return helper(name.title())\n\ndef main():\n    print(os.getcwd())\n")
	write("util.py", "def helper(x):\n    return x\n")
	return root
}

// cookbookBase writes the tree and commits it, with no change after the commit. It returns the root, a function that
// writes a file under it and a function that runs git in it.
func cookbookBase(t *testing.T) (string, func(name, body string), func(args ...string)) {
	t.Helper()
	root := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/fixture\n")
	write("pkg/a.go", "package pkg\n\nimport \"fmt\"\n\ntype T struct{}\n\nfunc A() {\n\tB()\n\tfmt.Println()\n}\n\nfunc B() {\n}\n")
	write("app.py", "import os\nfrom util import helper\n\nclass Greeter:\n    def hello(self, name):\n        return helper(name)\n\ndef main():\n    print(os.getcwd())\n")
	write("util.py", "def helper(x):\n    # identity\n    return x\n")
	// Recipe 17 asks which Go packages depend on pkg: cmd/app and svc import it, and cmd/tool reaches it through
	// svc, so the answer has three packages and one of them is a second-hop dependent.
	write("cmd/app/main.go", "package main\n\nimport \"example.com/fixture/pkg\"\n\nfunc main() {\n\tpkg.A()\n}\n")
	write("svc/svc.go", "package svc\n\nimport \"example.com/fixture/pkg\"\n\nfunc Run() {\n\tpkg.A()\n}\n")
	write("cmd/tool/main.go", "package main\n\nimport \"example.com/fixture/svc\"\n\nfunc main() {\n\tsvc.Run()\n}\n")
	write("web/index.ts", "import { add } from \"./lib\";\n\nexport function run(): number {\n  return add(1, 2);\n}\n")
	// The affected -keys recipe prints one key for this folder.
	write("ver/ver_test.go", "package ver\n\nimport \"testing\"\n\nfunc TestVersion(t *testing.T) {\n\tVersion()\n}\n")
	// Recipe 18 plans a window over a documented function.
	write("ver/ver.go", "package ver\n\n// Version names the release.\n// It is a doc line of the symbol below.\nfunc Version() string {\n\treturn \"1\"\n}\n")
	write("ver/README.md", "Call `Version()` after `go build ./...`.\n")
	write("web/lib.ts", "export function add(a: number, b: number): number {\n  return a + b;\n}\n")
	// Recipes 9 to 16 read these: a Dockerfile and a workflow with a path filter (inventory, pathfilters), a kustomize
	// directory with one resolvable and one missing resource (links), a Terraform file (resources) and the coverage
	// map the workflow check reads.
	write("Dockerfile", "FROM golang:1.22\nCOPY pkg/ /src/\nFROM alpine\n")
	write(".github/workflows/ci.yml", "name: ci\non:\n  push:\n    paths:\n      - \"web/index.ts\"\njobs:\n  web:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n      - uses: x/y@refs/heads/main\n      - uses: './.github/actions/setup'\n")
	// Recipe 29 lists the bytes that name the local action, for a rename.
	write(".github/actions/setup/action.yml", "name: setup\ndescription: set up the tree\nruns:\n  using: composite\n  steps:\n    - run: echo setup\n      shell: bash\n")
	write("notes.xyz", "no dialect reads this file\n")
	write("coverage.json", `{"schema_version":1,"coverage":[{"workflow":".github/workflows/ci.yml","job":"web","entries":["web/index.ts"]}]}`+"\n")
	write("deploy/kustomization.yaml", "resources:\n  - deployment.yaml\n  - missing.yaml\n")
	write("deploy/deployment.yaml", "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  template:\n    spec:\n      containers:\n        - name: web\n          image: example/web:1.0\n")
	write("infra-old/main.tf", "variable \"region\" {}\n")
	write("infra/main.tf", "resource \"aws_s3_bucket\" \"logs\" {\n  bucket = \"example-logs\"\n  acl    = var.acl\n}\n")
	write("rules.json", `{"schema_version":1,"rules":[`+
		`{"id":"app-not-util","from":["app.py"],"deny":["util.py"],"reason":"app reaches util through its package"},`+
		`{"id":"web-isolated","from":["web/**/*.ts"],"deny":["**/*.py"],"reason":"web stays out of the Python tree"}]}`+"\n")

	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "user.name=cookbook", "-c", "user.email=cookbook@invalid", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	return root, write, git
}

func buildLangBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bin, "fathom-lang")
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-o", exe, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func runIn(dir string, name string, args ...string) (stdout, stderr string, code int) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	code = 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			return o.String(), err.Error(), -1
		}
		code = ee.ExitCode()
	}
	return o.String(), e.String(), code
}

type atDocT struct {
	SchemaVersion int `json:"schema_version"`
	Queries       []struct {
		Path      string `json:"path"`
		Start     int    `json:"start"`
		End       int    `json:"end"`
		Status    string `json:"status"`
		Enclosing *struct {
			Name string `json:"name"`
		} `json:"enclosing"`
		Touched []struct {
			Name string `json:"name"`
		} `json:"touched"`
		Complete bool `json:"complete"`
	} `json:"queries"`
}

func decodeAt(t *testing.T, out string) atDocT {
	t.Helper()
	var d atDocT
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatalf("at output is not JSON: %v\n%s", err, out)
	}
	return d
}

type depsDocT struct {
	SchemaVersion int `json:"schema_version"`
	Files         []struct {
		Path  string `json:"path"`
		Edges []struct {
			Raw        string `json:"raw"`
			To         string `json:"to"`
			Resolution string `json:"resolution"`
		} `json:"edges"`
		Unknowns []struct {
			Code string `json:"code"`
			Raw  string `json:"raw"`
		} `json:"unknowns"`
	} `json:"files"`
}

type boundariesDocT struct {
	SchemaVersion int `json:"schema_version"`
	Rules         []struct {
		ID         string `json:"id"`
		Verdict    string `json:"verdict"`
		Violations []struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"violations"`
	} `json:"rules"`
}

// checkOutline asserts the text form's frame: a header line and a footer line around the nodes.
func checkOutline(t *testing.T, out string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "# ") || !strings.Contains(lines[0], " dialect=") ||
		!strings.HasPrefix(lines[len(lines)-1], "# symbols=") {
		t.Errorf("outline text has no header and footer frame:\n%s", out)
	}
}

// schemaVerb maps each schema the binary prints to the verb whose stdout it describes. A schema that describes a
// flag form maps to the verb of that form: deps-rows is `deps -rows`, rows is `extract -rows`, extract is the nested
// `extract` document.
var schemaVerb = map[string]string{
	"boundaries":          "boundaries",
	"capabilities":        "capabilities",
	"catalog-import":      "catalog",
	"contract-catalog":    "contract",
	"contract":            "contract",
	"delta":               "delta",
	"gitlab":              "gitlab",
	"pathfilters":         "pathfilters",
	"resources":           "resources",
	"resources-policies":  "resources",
	"rollup":              "rollup",
	"treedelta":           "treedelta",
	"package-record":      "prepare-package-record",
	"mutants":             "mutants",
	"receipt":             "receipt",
	"archive":             "extract",
	"dialects":            "dialects",
	"extract":             "extract",
	"rows":                "extract",
	"at":                  "at",
	"window":              "window",
	"outline":             "outline",
	"find":                "find",
	"occurrences":         "occurrences",
	"pack":                "pack",
	"dossier":             "dossier",
	"interface":           "interface",
	"interface-diff":      "interface",
	"segment":             "segment",
	"align":               "align",
	"roles":               "roles",
	"deps":                "deps",
	"deps-rows":           "deps",
	"deps-tree":           "deps",
	"links":               "links",
	"links-brief":         "links",
	"inventory":           "inventory",
	"facts":               "facts",
	"closure":             "closure",
	"closure-brief":       "closure",
	"closure-go-packages": "closure",
	"closure-rows":        "closure",
	"cycles":              "cycles",
	"paths":               "paths",
	"review":              "review",
	"review-brief":        "review",
	"needs":               "needs",
	"needs-target":        "needs",
	"annotate":            "annotate",
	"check":               "check",
	"keys":                "keys",
	"serve":               "serve",
	"lockfile":            "lockfile",
	"agent-config":        "agent-config",
	"delta-graphql":       "delta",
	"delta-cue":           "delta",
	"catalog-diff":        "catalog",
	"pathfilters-changed": "pathfilters",
	"owners":              "owners",
	"ignored":             "ignored",
	"compat":              "schema",
	"callkeys":            "callkeys",
	"envjoin":             "envjoin",
	"callfit":             "callfit",
	"unused-exports":      "unused-exports",
	"commands":            "commands",
}

// printedSchemaNames reads the names the binary accepts from the usage error of `schema` with no name.
func printedSchemaNames(t *testing.T, root string) []string {
	t.Helper()
	_, errw, _ := runIn(root, "fathom-lang", "schema")
	_, list, ok := strings.Cut(strings.TrimSpace(errw), "one name: ")
	if !ok {
		t.Fatalf("`fathom-lang schema` does not list its names: %q", errw)
	}
	var names []string
	for _, n := range strings.Split(list, ",") {
		n = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(n), "or "))
		if n != "" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	// Cross-check against the embedded schema files: the usage line and the files must name the same set.
	files, err := filepath.Glob(filepath.Join("schemas", "*.schema.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no embedded schema files found: %v", err)
	}
	var fromFiles []string
	for _, f := range files {
		fromFiles = append(fromFiles, strings.TrimSuffix(filepath.Base(f), ".schema.json"))
	}
	sort.Strings(fromFiles)
	if !reflect.DeepEqual(names, fromFiles) {
		t.Fatalf("schema names printed by the binary %v, schema files in schemas/ %v", names, fromFiles)
	}
	return names
}

func checkCookbookExtractJSON(t *testing.T, out string) {
	t.Helper()
	var d struct {
		SchemaVersion int `json:"schema_version"`
		Files         []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(out), &d); err != nil || d.SchemaVersion != 1 || len(d.Files) != 2 ||
		d.Files[0].Path != "pkg/a.go" || d.Files[1].Path != "util.py" {
		t.Errorf("extract output: %v\n%s", err, out)
	}
}

func checkDeps(t *testing.T, out string) {
	t.Helper()
	var d depsDocT
	if err := json.Unmarshal([]byte(out), &d); err != nil || d.SchemaVersion != 1 || len(d.Files) != 3 {
		t.Fatalf("deps output: %v, %d files\n%s", err, len(d.Files), out)
	}
	var resolved, unknownOS bool
	for _, f := range d.Files {
		for _, e := range f.Edges {
			if f.Path == "app.py" && e.To == "util.py" && e.Resolution == "file" {
				resolved = true
			}
		}
		for _, u := range f.Unknowns {
			if f.Path == "app.py" && u.Raw == "os" {
				unknownOS = true
			}
		}
	}
	if !resolved || !unknownOS {
		t.Errorf("deps: app.py -> util.py resolved=%v, unknown for os=%v\n%s", resolved, unknownOS, out)
	}
}

func checkBoundaries(t *testing.T, out string) {
	t.Helper()
	var d boundariesDocT
	if err := json.Unmarshal([]byte(out), &d); err != nil || d.SchemaVersion != 1 {
		t.Fatalf("boundaries output: %v\n%s", err, out)
	}
	got := map[string]string{}
	for _, r := range d.Rules {
		got[r.ID] = r.Verdict
	}
	want := map[string]string{"app-not-util": "violated", "web-isolated": "clean"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("boundaries verdicts = %v, want %v", got, want)
	}
}

// checkDiffSymbols asserts what recipe 3 must report on the fixture change: A and B in pkg/a.go and Greeter.hello in
// app.py, each found, and a stderr note for the hunk that removed a line from util.py.
func checkDiffSymbols(t *testing.T, out, errOut string) {
	t.Helper()
	d := decodeAt(t, out)
	type q struct {
		path, status, enclosing string
	}
	var got []q
	for _, x := range d.Queries {
		e := ""
		if x.Enclosing != nil {
			e = x.Enclosing.Name
		}
		got = append(got, q{x.Path, x.Status, e})
	}
	want := []q{{"app.py", "found", "Greeter.hello"}, {"pkg/a.go", "found", "A"}, {"pkg/a.go", "found", "B"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("diff symbols = %v, want %v", got, want)
	}
	if !strings.Contains(errOut, "util.py") || !strings.Contains(errOut, "not queried") {
		t.Errorf("a deletion-only hunk must be reported on stderr, got %q", errOut)
	}
}

func jsonLinesCheck(t *testing.T, check func([]byte) error, out string) {
	t.Helper()
	if err := validateRows(check, out); err != nil {
		t.Errorf("rows do not validate: %v", err)
	}
}

type recipeCase struct {
	exit   int
	schema string // the binary's schema the output must validate against, "" when none exists
	format string // json, jsonl or text
	check  func(t *testing.T, out, errOut string)
}

func TestAgentCookbook(t *testing.T) {
	for _, tool := range []string{"sh", "git", "xargs", "awk", "sed", "tar"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("the cookbook recipes use %s and the test must run them: %v", tool, err)
		}
	}
	bin := buildLangBinary(t)
	// Coverage is what a recipe ran, not what its text says: a wrapper named fathom-lang goes first on PATH, runs the
	// built binary and appends "RECIPE VERB STATUS HELP" to a log, so a comment, an echo or a quoted string never
	// counts, and neither does a failed call or a help call (executedFromLog).
	wrapDir, verbLog, capDir := t.TempDir(), filepath.Join(t.TempDir(), "verbs.log"), t.TempDir()
	// The wrapper also keeps the exact stdout bytes of each invocation (RECIPE.VERB.PID under capDir), so the
	// validator can prove the bytes it checks are what the verb printed (rawStdout). The package-record
	// command writes a file instead, so capture that file before the recipe removes it.
	wrapper := `#!/bin/sh
cap="$COOKBOOK_CAP_DIR/${COOKBOOK_RECIPE:-none}.${1:-}.$$"
"$COOKBOOK_REAL_BIN" "$@" > "$cap"
rc=$?
if [ "$1" = prepare-package-record ] && [ "$rc" -eq 0 ]; then
  prev=
  for a in "$@"; do
    if [ "$prev" = -out ]; then cp "$a" "$cap.record"; break; fi
    prev=$a
  done
fi
cat "$cap"
help=0
for a in "$@"; do
	case "$a" in -h|-help|--help|help) help=1 ;; esac
done
printf '%s %s %s %s\n' "${COOKBOOK_RECIPE:-}" "${1:-}" "$rc" "$help" >> "$COOKBOOK_VERB_LOG"
exit "$rc"
`
	if err := os.WriteFile(filepath.Join(wrapDir, "fathom-lang"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COOKBOOK_VERB_LOG", verbLog)
	t.Setenv("COOKBOOK_CAP_DIR", capDir)
	t.Setenv("COOKBOOK_REAL_BIN", filepath.Join(bin, "fathom-lang"))
	t.Setenv("PATH", wrapDir+string(os.PathListSeparator)+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := cookbookTree(t)

	// The binary's own schemas: the names come from the binary (the usage line of `schema` with no name), not from a
	// list kept here, so a schema added to the binary is picked up and must have a recipe (the guard below).
	schemaNames := printedSchemaNames(t, root)
	schemas := map[string]func([]byte) error{}
	for _, name := range schemaNames {
		out, errw, code := runIn(root, "fathom-lang", "schema", name)
		if code != 0 {
			t.Fatalf("fathom-lang schema %s: exit %d: %s", name, code, errw)
		}
		schemas[name] = schemaChecker(t, name, []byte(out))
	}
	// rawStdout: the bytes under validation must equal the stdout of one of the current recipe's own invocations of
	// the verb the schema describes (the wrapper's capture). A rewrite between the run and the check, or a recipe
	// that pipes the output through anything else, makes the bytes differ and is an error (F77-R6).
	// The package-record schema describes the file captured from the command, not its empty stdout.
	rawStdout := func(schema, out string) error {
		verb, ok := schemaVerb[schema]
		if !ok {
			return fmt.Errorf("schema %q has no row in schemaVerb", schema)
		}
		files, _ := filepath.Glob(filepath.Join(capDir, os.Getenv("COOKBOOK_RECIPE")+"."+verb+".*"))
		if schema == "deps-tree" {
			var companion struct {
				Digest string `json:"transport_sha256"`
			}
			if err := json.Unmarshal([]byte(out), &companion); err != nil {
				return fmt.Errorf("deps-tree recipe output is not its companion: %w", err)
			}
			for _, f := range files {
				if b, err := os.ReadFile(f); err == nil {
					digest := sha256.Sum256(b)
					if companion.Digest == hex.EncodeToString(digest[:]) {
						return nil
					}
				}
			}
			return fmt.Errorf("deps-tree companion does not bind any captured deps transport (%d captured)", len(files))
		}
		for _, f := range files {
			if schema == "package-record" && !strings.HasSuffix(f, ".record") {
				continue
			}
			if b, err := os.ReadFile(f); err == nil && string(b) == out {
				return nil
			}
		}
		return fmt.Errorf("the validated bytes are not the raw stdout of any %q invocation of %q (%d captured)", verb, os.Getenv("COOKBOOK_RECIPE"), len(files))
	}
	validate := func(t *testing.T, schema, format, out string) {
		t.Helper()
		if schema == "" {
			return
		}
		if err := rawStdout(schema, out); err != nil {
			t.Errorf("%v", err)
		}
		if format == "jsonl" {
			jsonLinesCheck(t, schemas[schema], out)
			return
		}
		if err := schemas[schema]([]byte(out)); err != nil {
			t.Errorf("output does not validate against %q: %v\n%s", schema, err, out)
		}
	}

	// Recipes: the exact text of each block, run with sh in the tree.
	recipes := parseCookbook(t)
	cases := map[string]recipeCase{
		"catalog-import":     {0, "catalog-import", "json", nil},
		"contract-catalog":   {0, "contract-catalog", "json", nil},
		"resources-policies": {0, "resources-policies", "json", nil},
		"package-record":     {0, "package-record", "json", nil},
		"outline":            {0, "", "text", func(t *testing.T, out, _ string) { checkOutline(t, out) }},
		"outline-json":       {0, "outline", "json", nil},
		"at-line": {0, "at", "json", func(t *testing.T, out, _ string) {
			d := decodeAt(t, out)
			if len(d.Queries) != 2 || d.Queries[0].Status != "found" || d.Queries[0].Enclosing == nil || d.Queries[0].Enclosing.Name != "Greeter.hello" ||
				d.Queries[1].Status != "found" || d.Queries[1].Enclosing == nil || d.Queries[1].Enclosing.Name != "A" {
				t.Errorf("at-line answers: %+v", d.Queries)
			}
		}},
		"at-range": {0, "at", "json", func(t *testing.T, out, _ string) {
			d := decodeAt(t, out)
			if len(d.Queries) != 1 || d.Queries[0].Status != "none" || d.Queries[0].Enclosing != nil || len(d.Queries[0].Touched) != 2 || !d.Queries[0].Complete {
				t.Errorf("at-range answer (no one symbol holds a range that spans A and B, and both are touched): %+v", d.Queries)
			}
		}},
		"diff-symbols":    {0, "at", "json", func(t *testing.T, out, e string) { checkDiffSymbols(t, out, e) }},
		"deps":            {0, "deps", "json", func(t *testing.T, out, _ string) { checkDeps(t, out) }},
		"deps-tree":       {0, "deps-tree", "json", nil},
		"boundaries":      {1, "boundaries", "json", func(t *testing.T, out, _ string) { checkBoundaries(t, out) }},
		"rows":            {0, "rows", "jsonl", nil},
		"deps-rows":       {0, "deps-rows", "jsonl", nil},
		"closure-rows":    {0, "closure-rows", "jsonl", nil},
		"extract-archive": {0, "archive", "jsonl", nil},
		"closure-brief":   {0, "closure-brief", "json", nil},
		"review-brief":    {0, "review-brief", "json", nil},
		"closure-go-packages": {0, "closure-go-packages", "json", func(t *testing.T, out, _ string) {
			var doc goPackageReport
			if err := json.Unmarshal([]byte(out), &doc); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range doc.Packages {
				got = append(got, p.Path)
			}
			if !doc.Complete || !slices.Equal(got, []string{"cmd/app", "cmd/tool", "pkg", "svc"}) {
				t.Errorf("go packages %v, complete %v, stoppers %+v", got, doc.Complete, doc.Stoppers)
			}
		}},
		"check-file": {0, "check", "json", func(t *testing.T, out, _ string) {
			var doc struct {
				Files []checkFile `json:"files"`
			}
			if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Files) != 1 {
				t.Fatalf("check output: %s (%v)", out, err)
			}
			if f := doc.Files[0]; f.Path != "pkg/a.go" || f.Error != "" || f.Dialect != "go" || !f.Checked || !f.Clean {
				t.Errorf("check verdict for pkg/a.go: %+v", f)
			}
		}},
		"annotate-hits": {0, "annotate", "jsonl", func(t *testing.T, out, _ string) {
			lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			if len(lines) != 2 {
				t.Fatalf("expected one row per search hit: %s", out)
			}
			for i, want := range []string{"A", "B"} {
				var row annotationRow
				if err := json.Unmarshal([]byte(lines[i]), &row); err != nil || row.Path != "pkg/a.go" ||
					row.Status != "found" || row.Enclosing == nil || row.Enclosing.Name != want {
					t.Errorf("annotation %d = %s, want %s (%v)", i, lines[i], want, err)
				}
			}
		}},
		"links-brief":   {0, "links-brief", "json", nil},
		"links":         {0, "links", "json", func(t *testing.T, out, _ string) { checkCookbookLinks(t, out) }},
		"link-operands": {0, "links", "json", func(t *testing.T, out, _ string) { checkCookbookLinkOperands(t, root, out) }},
		"inventory":     {0, "inventory", "json", func(t *testing.T, out, _ string) { checkCookbookInventory(t, out) }},
		"treedelta":     {0, "treedelta", "json", func(t *testing.T, out, _ string) { checkCookbookTreedelta(t, out) }},
		"resources":     {0, "resources", "json", func(t *testing.T, out, _ string) { checkCookbookResources(t, out) }},
		"pathfilters":   {1, "pathfilters", "json", func(t *testing.T, out, _ string) { checkCookbookPathfilters(t, out) }},
		"pathfilters-changed": {0, "pathfilters-changed", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"verdict": "skipped"`) || !strings.Contains(out, `"event": "push"`) {
				t.Errorf("pathfilters -changed: %s", out)
			}
		}},
		"catalog-contract": {0, "contract", "json", func(t *testing.T, out, _ string) { checkCookbookContract(t, out) }},
		"catalog-diff": {0, "catalog-diff", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"size"`) {
				t.Errorf("catalog diff: %s", out)
			}
		}},
		"capabilities":     {0, "capabilities", "json", func(t *testing.T, out, _ string) { checkCookbookCapabilities(t, out) }},
		"dialects":         {0, "dialects", "json", func(t *testing.T, out, _ string) { checkCookbookDialects(t, out) }},
		"readability-rows": {0, "rows", "jsonl", nil},
		"schema":           {0, "", "json", func(t *testing.T, out, _ string) { checkCookbookSchema(t, root, out) }},
		"compat":           {0, "compat", "json", nil},
		"rollup-script-edges": {0, "rollup", "json", func(t *testing.T, out, _ string) {
			var doc compose.RollupReport
			cookbookDecode(t, "rollup", out, &doc)
			const src, dst = "file:web/index.ts", "file:web/lib.ts"
			want := compose.RollupEdge{From: src, To: dst, Kind: "import", FileEdges: 1, Files: 1}
			d := doc.Dependents
			if !doc.ScriptEdges || !slices.Contains(doc.Edges, want) || d == nil || d.Of != dst || d.Complete || !slices.Equal(d.Units, []string{src}) {
				t.Errorf("want one import and an incomplete reverse answer for %s, got %+v and %+v", dst, doc.Edges, d)
			}
		}},
		"rollup-dependents": {0, "rollup", "json", func(t *testing.T, out, _ string) { checkCookbookRollup(t, root, out) }},
		"window":            {0, "window", "json", func(t *testing.T, out, _ string) { checkCookbookWindow(t, root, out) }},
		"delta":             {0, "delta", "json", func(t *testing.T, out, _ string) { checkCookbookDelta(t, root, out) }},
		"delta-graphql": {0, "delta-graphql", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"kind": "FIELD_REMOVED"`) || !strings.Contains(out, `"class": "breaking"`) {
				t.Errorf("delta-graphql: %s", out)
			}
		}},
		"delta-cue": {0, "delta-cue", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"field": "b"`) || !strings.Contains(out, `"class": "breaking"`) {
				t.Errorf("delta-cue: %s", out)
			}
		}},
		"delta-cue-folders": {0, "delta-cue", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"new_file": "new/a.cue"`) || !strings.Contains(out, `"class": "breaking"`) {
				t.Errorf("delta-cue-folders: %s", out)
			}
		}},
		"gitlab-pipeline": {0, "gitlab", "json", func(t *testing.T, out, _ string) {
			var d gitlabReport
			if err := json.Unmarshal([]byte(out), &d); err != nil || d.GitLabPipeline == nil {
				t.Fatalf("gitlab report: %v: %s", err, out)
			}
			if d.Complete || len(d.Jobs) != 1 || len(d.Links) != 2 {
				t.Errorf("gitlab recipe answers: %s", out)
			}
		}},
		"facts":                      {0, "facts", "json", func(t *testing.T, out, _ string) { checkCookbookFacts(t, root, out) }},
		"sbom":                       {0, "", "json", func(t *testing.T, out, _ string) { checkCookbookSBOM(t, root, out) }},
		"closure":                    {0, "closure", "json", func(t *testing.T, out, _ string) { checkCookbookClosure(t, root, out) }},
		"closure-floor":              {0, "closure", "json", func(t *testing.T, out, _ string) { checkCookbookClosureFloor(t, root, out) }},
		"closure-reverse":            {0, "closure", "json", func(t *testing.T, out, _ string) { checkCookbookClosureReverse(t, root, out) }},
		"closure-go-package-members": {0, "closure", "json", func(t *testing.T, out, _ string) { checkCookbookGoPackageClosure(t, out) }},
		"cycles":                     {0, "cycles", "json", func(t *testing.T, out, _ string) { checkCookbookCycles(t, root, out) }},
		"cycles-subtree":             {0, "cycles", "json", func(t *testing.T, out, _ string) { checkCookbookCyclesSubtree(t, root, out) }},
		"cycles-found":               {0, "cycles", "json", func(t *testing.T, out, _ string) { checkCookbookCyclesFound(t, out) }},
		"paths":                      {0, "paths", "json", func(t *testing.T, out, _ string) { checkCookbookPaths(t, root, out) }},
		"paths-none":                 {0, "paths", "json", func(t *testing.T, out, _ string) { checkCookbookPathsNone(t, root, out) }},
		"review":                     {0, "review", "json", func(t *testing.T, out, _ string) { checkCookbookReview(t, root, out) }},
		"extract-json":               {0, "extract", "json", func(t *testing.T, out, _ string) { checkCookbookExtractJSON(t, out) }},
		"needs":                      {0, "needs", "json", func(t *testing.T, out, _ string) { checkCookbookNeeds(t, out) }},
		"needs-target": {0, "needs-target", "json", func(t *testing.T, out, _ string) {
			var r needsTargetReport
			if err := json.Unmarshal([]byte(out), &r); err != nil || r.Set != compose.NeededComplete || len(r.Files) == 0 {
				t.Fatalf("expected a complete needed-file list: %s (%v)", out, err)
			}
		}},
		"prepare-package-record": {0, "needs", "json", func(t *testing.T, out, _ string) {
			var r needsReport
			if err := json.Unmarshal([]byte(out), &r); err != nil || !r.Complete || r.PackageRecord == nil || len(r.PackageRecord.SHA256) != 64 {
				t.Fatalf("expected a complete package-record proof: %s (%v)", out, err)
			}
		}},
		"needs-stopper":  {1, "needs", "json", func(t *testing.T, out, _ string) { checkCookbookNeedsStopper(t, out) }},
		"needs-check":    {0, "needs", "json", func(t *testing.T, out, _ string) { checkCookbookNeedsCheck(t, out) }},
		"needs-exposure": {0, "needs", "json", func(t *testing.T, out, _ string) { checkCookbookNeedsExposure(t, out) }},
		"needs-written":  {1, "needs", "json", func(t *testing.T, out, _ string) { checkCookbookNeedsWritten(t, out) }},
		"rows-sql-kit": {0, "", "text", func(t *testing.T, out, _ string) {
			for _, want := range []string{"CREATE VIEW", "rows_identity_duplicates", "engine sqlite"} {
				if !strings.Contains(out, want) {
					t.Errorf("the SQL kit does not contain %q:\n%s", want, out)
				}
			}
		}},
		"find": {0, "find", "jsonl", func(t *testing.T, out, _ string) {
			lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			if len(lines) != 2 {
				t.Fatalf("expected one symbol and one summary: %s", out)
			}
			var row findSymbol
			if err := json.Unmarshal([]byte(lines[0]), &row); err != nil || row.Row != "symbol" || row.Path != "pkg/a.go" ||
				row.Dialect != "go" || row.Match != "exact" || row.Symbol.Name != "A" {
				t.Errorf("unexpected find candidate: %s (%v)", lines[0], err)
			}
			var summary findSummary
			if err := json.Unmarshal([]byte(lines[1]), &summary); err != nil || summary.Row != "summary" || summary.Truncated ||
				summary.FilesRead == 0 {
				t.Errorf("unexpected find summary: %s (%v)", lines[1], err)
			}
		}},
		"keys": {0, "keys", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"digest":"sha256:`) {
				t.Errorf("keys printed no digest")
			}
		}},
		"agent-config": {0, "agent-config", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"class":"floating"`) || !strings.Contains(out, `"form":"reference"`) || strings.Contains(out, "demo-server") {
				t.Errorf("agent config listing: %s", out)
			}
		}},
		"mutants": {0, "mutants", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"unknown": []`) {
				t.Errorf("mutants listing: %s", out)
			}
		}},
		"affected-keys": {0, "affected-keys", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"path": "ver"`) {
				t.Errorf("affected -keys printed no unit: %s", out)
			}
		}},
		"receipt": {0, "receipt", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"answer": "inside"`) {
				t.Errorf("receipt: %s", out)
			}
		}},
		"owners": {0, "owners", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"status":"owned","line":2`) || !strings.Contains(out, `{"kind":"email"}`) || strings.Contains(out, "example.com") {
				t.Errorf("owners: %s", out)
			}
		}},
		"ignored": {0, "ignored", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"status":"ignored","file":".gitignore","line":1`) || !strings.Contains(out, `"status":"not-ignored","file":".gitignore","line":2`) {
				t.Errorf("ignored: %s", out)
			}
		}},
		"lockfile": {0, "lockfile", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"install_name":"renamed"`) || strings.Contains(out, "example.test") {
				t.Errorf("lockfile listing: %s", out)
			}
		}},
		"serve": {0, "serve", "jsonl", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"methods":["at","boundaries","closure","deps","describe","extract","find","mentions","outline","overlay","window"]`) {
				t.Errorf("serve describe: %s", out)
			}
		}},
		"interface-diff": {0, "interface-diff", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"class": "breaking"`) {
				t.Errorf("interface-diff: %s", out)
			}
		}},
		"callkeys-tables": {0, "callkeys", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"measured": false`) {
				t.Errorf("callkeys-tables: %s", out)
			}
		}},
		"callkeys-routes": {0, "callkeys", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"table": "routes"`) {
				t.Errorf("callkeys-routes: %s", out)
			}
		}},
		"callkeys-crypto": {0, "callkeys", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"table": "crypto"`) {
				t.Errorf("callkeys-crypto: %s", out)
			}
		}},
		"callkeys": {0, "callkeys", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"looked_for"`) {
				t.Errorf("callkeys: %s", out)
			}
		}},
		"envjoin": {0, "envjoin", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"exact-name"`) {
				t.Errorf("envjoin: %s", out)
			}
		}},
		"callfit": {0, "callfit", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"complete": true`) {
				t.Errorf("callfit: %s", out)
			}
		}},
		"unused-exports": {0, "unused-exports", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"spare"`) || !strings.Contains(out, `"page"`) {
				t.Errorf("unused-exports: %s", out)
			}
		}},
		"segment": {0, "segment", "json", nil},
		"schema-compat": {0, "compat", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"schemas_compared"`) || !strings.Contains(out, `"deps-rows"`) {
				t.Errorf("schema-compat: %s", out)
			}
		}},
		"align": {0, "align", "json", nil},
		"splice": {0, "", "", func(t *testing.T, out, _ string) {
			if !strings.HasPrefix(out, "package ") {
				t.Errorf("splice: %s", out)
			}
		}},
		"interface": {0, "interface", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"partial": []`) {
				t.Errorf("interface: %s", out)
			}
		}},
		"dossier": {0, "dossier", "json", func(t *testing.T, out, _ string) {
			var doc dossierTestDoc
			if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Sections) != 6 {
				t.Errorf("dossier: %v", err)
			}
		}},
		"pack": {0, "pack", "jsonl", func(t *testing.T, out, _ string) {
			for _, want := range []string{`"row":"span","path":"pkg/a.go"`, `"step":"anchor"`, `"step":"referrer"`, `"row":"summary"`} {
				if !strings.Contains(out, want) {
					t.Errorf("pack lacks %s: %s", want, out)
				}
			}
		}},
		"roles": {0, "roles", "jsonl", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"path":"pkg/a.go","role":"source","rule":"default-source"`) {
				t.Errorf("unexpected roles: %s", out)
			}
		}},
		"commands": {0, "commands", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"kinds_read": [`) {
				t.Errorf("commands: %s", out)
			}
		}},
		"occurrences": {0, "occurrences", "jsonl", func(t *testing.T, out, _ string) {
			lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			want := []struct {
				path string
				line uint64
			}{
				{"cmd/app/main.go", 6},
				{"pkg/a.go", 7},
				{"svc/svc.go", 6},
			}
			if len(lines) != len(want)+1 {
				t.Fatalf("expected three lexical file rows and a summary: %s", out)
			}
			for i, match := range want {
				var row occurrenceFileRow
				if err := json.Unmarshal([]byte(lines[i]), &row); err != nil || row.Path != match.path ||
					len(row.Ranges) != 1 || row.Ranges[0].Line != match.line || row.Ranges[0].Col != 6 {
					t.Errorf("unexpected authored range: %s (%v)", lines[i], err)
				}
			}
			last := lines[len(want)]
			var summary occurrenceSummaryRow
			if err := json.Unmarshal([]byte(last), &summary); err != nil || summary.FilesRead != 12 {
				t.Errorf("unexpected lexical summary: %s (%v)", last, err)
			}
		}},

		"closure-go-config": {0, "closure", "json", func(t *testing.T, out, _ string) {
			checkCookbookGoPackageClosure(t, out)
			var report closureReport
			if err := json.Unmarshal([]byte(out), &report); err != nil {
				t.Fatal(err)
			}
			if report.GoConfig != "linux/amd64/cgo0" {
				t.Fatalf("configured closure did not disclose the chosen build: %s", out)
			}
		}},
	}
	sqlNames := []string{"sql-setup", "sql-symbols-per-kind", "sql-longest-symbols", "sql-refs-without-target",
		"sql-deps-setup", "sql-deps-dependents", "sql-deps-undecided", "sql-readability-setup", "sql-readability", "sql-readability-unread",
		"sql-graph-setup", "sql-graph-closure", "sql-graph-reverse", "sql-graph-path", "sql-graph-not-reached"}

	for _, v := range slices.Sorted(maps.Keys(verbTests)) {
		for name, rc := range verbTests[v].Cases {
			if _, ok := cases[name]; ok {
				t.Fatalf("verb %s: recipe %q is already a case", v, name)
			}
			cases[name] = rc
		}
	}

	t.Run("cookbook-names-match-the-test", func(t *testing.T) {
		var have, want []string
		for n := range recipes {
			have = append(have, n)
		}
		for n := range cases {
			want = append(want, n)
		}
		want = append(want, sqlNames...)
		sort.Strings(have)
		sort.Strings(want)
		if !reflect.DeepEqual(have, want) {
			t.Fatalf("recipes in the cookbook %v, recipes the test runs %v", have, want)
		}
	})

	outputs := map[string]string{}
	for name, rc := range cases {
		t.Run("recipe/"+name, func(t *testing.T) {
			t.Setenv("COOKBOOK_RECIPE", name)
			body, ok := recipes[name]
			if !ok {
				t.Fatalf("the cookbook has no recipe %q", name)
			}
			dir := root
			if name == "unused-exports" {
				// It needs a JavaScript module, and adding one to the shared tree changes what other recipes count.
				dir = writeTree(t, map[string]string{
					"menu.js": "export const open = 1, spare = 2;\n",
					"main.js": "import { open } from './menu.js';\n",
					"page.ts": "export const page = 1;\n",
				})
			}
			out, errOut, code := runIn(dir, "sh", "-c", body)
			if code != rc.exit {
				t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", code, rc.exit, out, errOut)
			}
			validate(t, rc.schema, rc.format, out)
			if rc.check != nil {
				rc.check(t, out, errOut)
			}
			outputs[name] = out
		})
	}

	// Every schema the binary prints is proven by a recipe: some executed recipe whose raw output validates against
	// it (stdout or the package-record file, unchanged, F77-R6) and whose logged verb is the verb the
	// schema describes. A new schema with no row in schemaVerb, or with no recipe, fails here.
	t.Run("every-schema-has-a-recipe", func(t *testing.T) {
		logged, err := os.ReadFile(verbLog)
		if err != nil {
			t.Fatal(err)
		}
		executed := executedFromLog(string(logged))
		for _, name := range schemaNames {
			verb, ok := schemaVerb[name]
			if !ok {
				t.Errorf("schema %q is printed by the binary and has no row in schemaVerb", name)
				continue
			}
			proven := false
			for recipe, rc := range cases {
				if rc.schema == name && executed[recipe][verb] {
					proven = true
				}
			}
			if !proven {
				t.Errorf("schema %q (verb %q): no executed recipe validates its raw output against it", name, verb)
			}
		}
		for name := range schemaVerb {
			if _, ok := schemas[name]; !ok {
				t.Errorf("schemaVerb names %q, which the binary does not print", name)
			}
		}
		for recipe, rc := range cases {
			if rc.schema != "" {
				if _, ok := schemas[rc.schema]; !ok {
					t.Errorf("recipe %q validates against %q, which the binary does not print", recipe, rc.schema)
				}
			}
		}
	})

	// The raw-bytes check catches a rewrite: the exact stdout passes, the same text with one byte changed fails.
	t.Run("validate-takes-raw-output", func(t *testing.T) {
		t.Setenv("COOKBOOK_RECIPE", "outline-json")
		out := outputs["outline-json"]
		if out == "" {
			t.Fatal("no captured output for outline-json")
		}
		if err := rawStdout("outline", out); err != nil {
			t.Errorf("exact stdout rejected: %v", err)
		}
		if err := rawStdout("outline", out+" "); err == nil {
			t.Error("a rewritten stdout was accepted")
		}
	})

	// Coverage is what the recipes ran. Every published verb must have run, in the recipe mapped to it.
	t.Run("verbs-executed", func(t *testing.T) {
		logged, err := os.ReadFile(verbLog)
		if err != nil {
			t.Fatalf("no recipe ran fathom-lang: %v", err)
		}
		executed := executedFromLog(string(logged))
		inUsage, dispatched := publishedVerbs(readMain(t))
		plan, err := os.ReadFile("../../docs/plans/library-excellence.md")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range verbGuardProblems(verbGuardInput{
			Usage: inUsage, Dispatch: dispatched,
			VerbRecipes: cookbookVerbRecipes, Pending: cookbookPendingVerbs, Recipes: recipes, Plan: string(plan), Executed: executed,
		}) {
			t.Error(p)
		}
	})

	// Recipe 15 counts the files Git tracks. A file Git does not track is not in the population, readable or not.
	t.Run("recipe/readability-tracked-population", func(t *testing.T) {
		t.Setenv("COOKBOOK_RECIPE", "readability-tracked-population")
		dir := cookbookTree(t)
		const untracked = "scratch/untracked.py"
		if err := os.MkdirAll(filepath.Join(dir, "scratch"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(untracked)), []byte("def stray():\n    return 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if tracked, _, _ := runIn(dir, "git", "ls-files", "--", untracked); tracked != "" {
			t.Fatalf("the fixture file %s is tracked: %q", untracked, tracked)
		}
		// The file reads: with its path named, the reader returns a Python file row, so only the population drops it.
		named, errOut, code := runIn(dir, "fathom-lang", "extract", "-walk", "-rows", untracked)
		if code != 0 || !strings.Contains(named, `"path":"`+untracked+`"`) {
			t.Fatalf("the reader does not read the untracked file (exit %d): %s%s", code, named, errOut)
		}
		out, errOut, code := runIn(dir, "sh", "-c", recipes["readability-rows"])
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errOut)
		}
		listed, _, _ := runIn(dir, "git", "ls-files", "-z")
		want := strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00")
		sort.Strings(want)
		var got []string
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			var r struct {
				Row  string `json:"row"`
				Path string `json:"path"`
			}
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatalf("row %q: %v", line, err)
			}
			if r.Row == "file" {
				got = append(got, r.Path)
			}
		}
		sort.Strings(got)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the population is %v, want exactly the tracked files %v", got, want)
		}
		for _, g := range got {
			if g == untracked {
				t.Errorf("the untracked file %s is in the counted population", untracked)
			}
		}
	})

	// Displayed samples are checked against what the recipe printed.
	t.Run("samples", func(t *testing.T) {
		samples := parseSamples(t)
		want := map[string]string{"outline": "outline", "at-line": "at-line", "deps": "deps"}
		for name, recipe := range want {
			sb, ok := samples[name]
			if !ok {
				t.Errorf("the cookbook has no sample %q", name)
				continue
			}
			checkSample(t, name, sb, outputs[recipe])
		}
		if len(samples) != len(want) {
			t.Errorf("samples in the cookbook %d, samples the test checks %d", len(samples), len(want))
		}
	})

	// Recipe 6: the rows loaded into SQLite through the driver already in go.mod, then the three queries.
	t.Run("recipe/sql", func(t *testing.T) {
		rows := outputs["rows"]
		if rows == "" {
			t.Fatal("the rows recipe produced no output")
		}
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`CREATE TABLE rows (doc TEXT)`); err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSuffix(rows, "\n"), "\n") {
			if _, err := db.Exec(`INSERT INTO rows (doc) VALUES (?)`, line); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(recipes["sql-setup"]); err != nil {
			t.Fatalf("sql-setup: %v", err)
		}
		query := func(name string) [][]any {
			rs, err := db.Query(recipes[name])
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			defer rs.Close()
			cols, _ := rs.Columns()
			var all [][]any
			for rs.Next() {
				vals := make([]any, len(cols))
				ptrs := make([]any, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rs.Scan(ptrs...); err != nil {
					t.Fatal(err)
				}
				for i, v := range vals {
					if b, ok := v.([]byte); ok {
						vals[i] = string(b)
					}
				}
				all = append(all, vals)
			}
			return all
		}

		// The independent reference: the nested document of the same files.
		list, _, _ := runIn(root, "git", "ls-files", "-z", "--", "*.go", "*.py", "*.ts")
		files := strings.Split(strings.TrimSuffix(list, "\x00"), "\x00")
		nested, errw, code := runIn(root, "fathom-lang", append([]string{"extract", "-walk"}, files...)...)
		if code != 0 {
			t.Fatalf("extract: exit %d: %s", code, errw)
		}
		var doc struct {
			Files []struct {
				Path   string `json:"path"`
				Result struct {
					Dialect string `json:"dialect"`
					Symbols []struct {
						Name      string `json:"name"`
						Canonical string `json:"canonical"`
						Line      int    `json:"line"`
						EndLine   int    `json:"end_line"`
					} `json:"symbols"`
					References []struct {
						ToKey string `json:"to_key"`
					} `json:"references"`
				} `json:"result"`
			} `json:"files"`
		}
		if err := json.Unmarshal([]byte(nested), &doc); err != nil {
			t.Fatal(err)
		}

		// Q1: symbols per canonical kind per file.
		var want1 [][]any
		type kc struct{ path, canonical string }
		count := map[kc]int64{}
		for _, f := range doc.Files {
			for _, s := range f.Result.Symbols {
				count[kc{f.Path, s.Canonical}]++
			}
		}
		for k, n := range count {
			want1 = append(want1, []any{k.path, k.canonical, n})
		}
		sort.Slice(want1, func(i, j int) bool {
			if want1[i][0] != want1[j][0] {
				return want1[i][0].(string) < want1[j][0].(string)
			}
			return want1[i][1].(string) < want1[j][1].(string)
		})
		if got := query("sql-symbols-per-kind"); len(want1) < 6 || !reflect.DeepEqual(got, want1) {
			t.Errorf("symbols per kind per file:\n got %v\nwant %v (and at least 6 groups)", got, want1)
		}

		// Q2: the five longest symbols whose span is known.
		type span struct {
			path, name string
			lines, ln  int64
		}
		var spans []span
		for _, f := range doc.Files {
			for _, s := range f.Result.Symbols {
				if s.Line > 0 && s.EndLine >= s.Line {
					spans = append(spans, span{f.Path, s.Name, int64(s.EndLine - s.Line + 1), int64(s.Line)})
				}
			}
		}
		sort.Slice(spans, func(i, j int) bool {
			a, b := spans[i], spans[j]
			if a.lines != b.lines {
				return a.lines > b.lines
			}
			if a.path != b.path {
				return a.path < b.path
			}
			if a.name != b.name {
				return a.name < b.name
			}
			return a.ln < b.ln
		})
		var want2 [][]any
		for _, s := range spans[:5] {
			want2 = append(want2, []any{s.path, s.name, s.lines})
		}
		if got := query("sql-longest-symbols"); !reflect.DeepEqual(got, want2) {
			t.Errorf("longest symbols:\n got %v\nwant %v", got, want2)
		}

		// Q3: references whose target is not a symbol of the same file, per file.
		var want3 [][]any
		for _, f := range doc.Files {
			var n int64
			for _, r := range f.Result.References {
				if r.ToKey == "" {
					n++
				}
			}
			if n > 0 {
				want3 = append(want3, []any{f.Path, f.Result.Dialect, n})
			}
		}
		sort.Slice(want3, func(i, j int) bool { return want3[i][0].(string) < want3[j][0].(string) })
		if got := query("sql-refs-without-target"); len(want3) == 0 || !reflect.DeepEqual(got, want3) {
			t.Errorf("references without an in-file target:\n got %v\nwant %v (and at least one file)", got, want3)
		}
	})

	// Recipe 15: the capability matrix joined with the row export, in SQLite.
	t.Run("recipe/sql-readability", func(t *testing.T) {
		rows := outputs["readability-rows"]
		if rows == "" || outputs["capabilities"] == "" || outputs["dialects"] == "" {
			t.Fatal("the readability recipes produced no output")
		}
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		for _, ddl := range []string{`CREATE TABLE rows (doc TEXT)`, `CREATE TABLE caps (doc TEXT)`, `CREATE TABLE dia (doc TEXT)`} {
			if _, err := db.Exec(ddl); err != nil {
				t.Fatal(err)
			}
		}
		for _, line := range strings.Split(strings.TrimSuffix(rows, "\n"), "\n") {
			if _, err := db.Exec(`INSERT INTO rows (doc) VALUES (?)`, line); err != nil {
				t.Fatal(err)
			}
		}
		// A document is one row: the loader must not split it on its line breaks.
		var caps, dia bytes.Buffer
		if err := json.Compact(&caps, []byte(outputs["capabilities"])); err != nil {
			t.Fatal(err)
		}
		if err := json.Compact(&dia, []byte(outputs["dialects"])); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO caps (doc) VALUES (?)`, caps.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO dia (doc) VALUES (?)`, dia.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(recipes["sql-readability-setup"]); err != nil {
			t.Fatalf("sql-readability-setup: %v", err)
		}

		// The independent reference: the same rows and matrix decoded in Go.
		type tally struct{ files, whole int }
		want := map[string]*tally{}
		unread := map[string]int{}
		for _, line := range strings.Split(strings.TrimSuffix(rows, "\n"), "\n") {
			var r struct {
				Row, Dialect, Skipped, Error string
				Incomplete                   bool
			}
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatal(err)
			}
			if r.Row != "file" {
				continue
			}
			if r.Dialect == "" {
				unread[r.Skipped]++
				continue
			}
			tl := want[r.Dialect]
			if tl == nil {
				tl = &tally{}
				want[r.Dialect] = tl
			}
			tl.files++
			if !r.Incomplete && r.Skipped == "" && r.Error == "" {
				tl.whole++
			}
		}
		var cd, dd cookbookCapDoc
		cookbookDecode(t, "capabilities", outputs["capabilities"], &cd)
		cookbookDecode(t, "dialects", outputs["dialects"], &dd)
		for _, d := range []string{"go", "python", "typescript"} {
			if want[d] == nil {
				t.Fatalf("the tree has no %s file in the row export", d)
			}
		}

		rs, err := db.Query(recipes["sql-readability"])
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Close()
		got := map[string]bool{}
		for rs.Next() {
			var dialect, level, grade, read, span, deps sql.NullString
			var files, whole, incomplete int
			if err := rs.Scan(&dialect, &files, &whole, &incomplete, &level, &grade, &read, &span, &deps); err != nil {
				t.Fatal(err)
			}
			got[dialect.String] = true
			t.Logf("report %s files=%d whole=%d incomplete=%d level=%s grade=%s read=%s span=%s deps=%s", dialect.String, files, whole, incomplete, level.String, grade.String, read.String, span.String, deps.String)
			w := want[dialect.String]
			if w == nil || files != w.files || whole != w.whole || incomplete != w.files-w.whole {
				t.Errorf("%s: files %d whole %d incomplete %d, want %+v", dialect.String, files, whole, incomplete, w)
			}
			if read.String != cd.state(dialect.String, "read") || span.String != cd.state(dialect.String, "span") || deps.String != cd.state(dialect.String, "deps") {
				t.Errorf("%s: read/span/deps %q/%q/%q differ from the matrix", dialect.String, read.String, span.String, deps.String)
			}
			var wl, wg string
			for _, di := range dd.Dialects {
				if di.ID == dialect.String {
					wl, wg = di.Level, di.Grade
				}
			}
			if level.String != wl || grade.String != wg {
				t.Errorf("%s: level/grade %q/%q, want %q/%q", dialect.String, level.String, grade.String, wl, wg)
			}
			if dialect.String == "go" && (read.String != "proven" || deps.String != "partial" || whole != files) {
				t.Errorf("go: read %q deps %q whole %d of %d", read.String, deps.String, whole, files)
			}
		}
		if err := rs.Err(); err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Errorf("the report has dialects %v, the rows have %d", got, len(want))
		}

		// The unread query lists every file no dialect read, by reason.
		us, err := db.Query(recipes["sql-readability-unread"])
		if err != nil {
			t.Fatal(err)
		}
		defer us.Close()
		gotUnread := map[string]int{}
		for us.Next() {
			var reason string
			var n int
			if err := us.Scan(&reason, &n); err != nil {
				t.Fatal(err)
			}
			gotUnread[reason] = n
			t.Logf("unread %q=%d", reason, n)
		}
		if !reflect.DeepEqual(unread, map[string]int{"unclassified": 1}) {
			t.Errorf("the reference should find the one file no dialect reads (notes.xyz) as unclassified, got %v", unread)
		}
		if !reflect.DeepEqual(gotUnread, unread) {
			t.Errorf("unread %v, want %v", gotUnread, unread)
		}
	})

	// The SQL kit the rows-sql-kit recipe prints, run as the recipe says: load the export into rows_raw (the
	// sqlite3 shell's dot-commands removed, the program inserts each line), check the duplicates view first, then
	// hold rows_file to the export's own file rows.
	t.Run("recipe/rows-sql-kit-run", func(t *testing.T) {
		kit, rows := outputs["rows-sql-kit"], outputs["rows"]
		if kit == "" || rows == "" {
			t.Fatal("the rows-sql-kit or rows recipe produced no output")
		}
		var script []string
		for _, line := range strings.Split(kit, "\n") {
			if !strings.HasPrefix(line, ".") {
				script = append(script, line)
			}
		}
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(strings.Join(script, "\n")); err != nil {
			t.Fatalf("the kit does not run: %v", err)
		}
		wantFiles := 0
		for _, line := range strings.Split(strings.TrimSuffix(rows, "\n"), "\n") {
			if _, err := db.Exec(`INSERT INTO rows_raw (line) VALUES (?)`, line); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(line, `"row":"file"`) {
				wantFiles++
			}
		}
		var dup, files int
		if err := db.QueryRow(`SELECT COUNT(*) FROM rows_identity_duplicates`).Scan(&dup); err != nil || dup != 0 {
			t.Errorf("rows_identity_duplicates has %d rows (err %v), want 0", dup, err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM rows_file`).Scan(&files); err != nil || files != wantFiles || files == 0 {
			t.Errorf("rows_file has %d rows (err %v), the export has %d file rows", files, err, wantFiles)
		}
	})

	t.Run("recipe/sql-deps", func(t *testing.T) {
		rows := outputs["deps-rows"]
		if rows == "" {
			t.Fatal("the deps-rows recipe produced no output")
		}
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`CREATE TABLE rows (doc TEXT)`); err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSuffix(rows, "\n"), "\n") {
			if _, err := db.Exec(`INSERT INTO rows (doc) VALUES (?)`, line); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(recipes["sql-deps-setup"]); err != nil {
			t.Fatalf("sql-deps-setup: %v", err)
		}
		list, _, _ := runIn(root, "git", "ls-files", "-z", "--", "*.go", "*.py", "*.ts")
		files := strings.Split(strings.TrimSuffix(list, "\x00"), "\x00")
		nested, errw, code := runIn(root, "fathom-lang", append([]string{"deps"}, files...)...)
		if code != 0 {
			t.Fatalf("deps: exit %d: %s", code, errw)
		}
		var doc struct {
			Files []struct {
				Path     string `json:"path"`
				Complete bool   `json:"complete"`
				Edges    []struct {
					To         string `json:"to"`
					Resolution string `json:"resolution"`
				} `json:"edges"`
				Unknowns []struct {
					Code        string   `json:"code"`
					DecidableBy []string `json:"decidable_by"`
				} `json:"unknowns"`
			} `json:"files"`
		}
		if err := json.Unmarshal([]byte(nested), &doc); err != nil {
			t.Fatal(err)
		}
		const target = "web/lib.ts"
		var wantAnswers, wantUndecided [][]any
		counts := map[string]int{}
		for _, f := range doc.Files {
			depends := false
			for _, e := range f.Edges {
				if e.To == target && e.Resolution == "file" {
					depends = true
				}
			}
			answer := "undecided"
			switch {
			case depends:
				answer = "depends"
			case f.Complete:
				answer = "no"
			}
			counts[answer]++
			wantAnswers = append(wantAnswers, []any{f.Path, answer})
			if answer == "undecided" {
				for _, u := range f.Unknowns {
					by, _ := json.Marshal(u.DecidableBy)
					wantUndecided = append(wantUndecided, []any{f.Path, u.Code, string(by)})
				}
			}
		}
		scan := func(name string) [][]any {
			rs, err := db.Query(recipes[name])
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			defer rs.Close()
			cols, _ := rs.Columns()
			var all [][]any
			for rs.Next() {
				vals := make([]any, len(cols))
				ptrs := make([]any, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rs.Scan(ptrs...); err != nil {
					t.Fatal(err)
				}
				for i, v := range vals {
					if b, ok := v.([]byte); ok {
						vals[i] = string(b)
					}
				}
				all = append(all, vals)
			}
			return all
		}
		if got := scan("sql-deps-dependents"); !reflect.DeepEqual(got, wantAnswers) {
			t.Errorf("dependents of %s:\n got %v\nwant %v", target, got, wantAnswers)
		}
		// The fixture proves the refusal: a file with no edge to the target that is not complete is undecided, and
		// never "no".
		if counts["depends"] == 0 || counts["undecided"] == 0 || counts["no"] == 0 {
			t.Errorf("the fixture must hold a dependent, an undecided and a no file, got %v", counts)
		}
		for _, r := range wantAnswers {
			if r[1] == "no" {
				var complete bool
				for _, f := range doc.Files {
					if f.Path == r[0] {
						complete = f.Complete
					}
				}
				if !complete {
					t.Errorf("%v answered no for a file that is not complete", r)
				}
			}
		}
		if got := scan("sql-deps-undecided"); len(wantUndecided) == 0 || !reflect.DeepEqual(got, wantUndecided) {
			t.Errorf("undecided files:\n got %v\nwant %v (and at least one)", got, wantUndecided)
		}
	})

	// Tools: the argv template of each definition, filled from its own example input, run in the tree.
	tools := parseTools(t)
	t.Run("tools/file", func(t *testing.T) {
		if tools.SchemaVersion != 1 || !tools.Provisional {
			t.Errorf("tools.json must carry schema_version 1 and provisional true: %+v", tools)
		}
	})
	type toolCase struct {
		exit  int
		check func(t *testing.T, out, errOut string)
	}
	toolCases := map[string]toolCase{
		"outline_file": {0, func(t *testing.T, out, _ string) { checkOutline(t, out) }},
		"enclosing_symbol": {0, func(t *testing.T, out, _ string) {
			d := decodeAt(t, out)
			if len(d.Queries) != 1 || d.Queries[0].Status != "found" || d.Queries[0].Enclosing == nil || d.Queries[0].Enclosing.Name != "Greeter.hello" {
				t.Errorf("enclosing_symbol: %+v", d.Queries)
			}
		}},
		"symbols_touched_by_diff": {0, func(t *testing.T, out, e string) { checkDiffSymbols(t, out, e) }},
		"file_dependencies":       {0, func(t *testing.T, out, _ string) { checkDeps(t, out) }},
		"boundary_check":          {1, func(t *testing.T, out, _ string) { checkBoundaries(t, out) }},
		"tree_rows":               {0, nil},
		"symbols_named_in_docs":   {0, func(t *testing.T, out, _ string) { checkMentions(t, out) }},
	}
	var seen []string
	for _, tool := range tools.Tools {
		seen = append(seen, tool.Name)
		tc, ok := toolCases[tool.Name]
		t.Run("tool/"+tool.Name, func(t *testing.T) {
			if !ok {
				t.Fatalf("no test case for tool %q", tool.Name)
			}
			if tool.Description == "" || len(tool.Command) == 0 || tool.Command[0] == "" {
				t.Fatalf("a tool needs a description and a command: %+v", tool)
			}
			// Input schema: compiles, accepts its own example, rejects an empty input when something is required.
			check := schemaChecker(t, tool.Name+" input", mustJSON(t, tool.InputSchema))
			if err := check(mustJSON(t, tool.ExampleInput)); err != nil {
				t.Fatalf("example_input does not validate against input_schema: %v", err)
			}
			if req, _ := tool.InputSchema["required"].([]any); len(req) > 0 {
				if err := check([]byte(`{}`)); err == nil {
					t.Errorf("input_schema accepts an empty input but requires %v", req)
				}
			}
			if _, ok := tool.ExitCodes[fmt.Sprint(tc.exit)]; !ok {
				t.Errorf("exit_codes does not declare exit %d: %v", tc.exit, tool.ExitCodes)
			}
			argv := expandCommand(t, tool.Command, tool.ExampleInput)
			t.Setenv("COOKBOOK_RECIPE", "tool-"+tool.Name)
			out, errOut, code := runIn(root, argv[0], argv[1:]...)
			if code != tc.exit {
				t.Fatalf("%v: exit %d, want %d\nstdout: %s\nstderr: %s", argv, code, tc.exit, out, errOut)
			}
			if _, ok := tool.ExitCodes[fmt.Sprint(code)]; !ok {
				t.Errorf("exit %d is not declared in exit_codes %v", code, tool.ExitCodes)
			}
			validate(t, tool.Output.Schema, tool.Output.Format, out)
			if tc.check != nil {
				tc.check(t, out, errOut)
			}
		})
	}
	sort.Strings(seen)
	var wantTools []string
	for n := range toolCases {
		wantTools = append(wantTools, n)
	}
	sort.Strings(wantTools)
	if !reflect.DeepEqual(seen, wantTools) {
		t.Errorf("tools in tools.json %v, tools the test runs %v", seen, wantTools)
	}

	// The diff script is one text in two places.
	t.Run("diff-script-is-one-text", func(t *testing.T) {
		for _, tool := range tools.Tools {
			if tool.Name != "symbols_touched_by_diff" {
				continue
			}
			if len(tool.Command) < 3 || tool.Command[0] != "sh" || tool.Command[1] != "-c" {
				t.Fatalf("symbols_touched_by_diff must be sh -c SCRIPT: %v", tool.Command)
			}
			if tool.Command[2]+"\n" != recipes["diff-symbols"] {
				t.Errorf("the script in tools.json differs from the cookbook recipe:\n%s\n--- vs ---\n%s", tool.Command[2], recipes["diff-symbols"])
			}
		}
	})

	// CH-D3: a diff whose every change goes unqueried must not look like "no symbol touched".
	t.Run("diff-unqueried-changes", func(t *testing.T) {
		var script string
		for _, tool := range tools.Tools {
			if tool.Name == "symbols_touched_by_diff" {
				script = tool.Command[2]
				for _, code := range []string{"0", "2", "3"} {
					if _, ok := tool.ExitCodes[code]; !ok {
						t.Errorf("exit_codes does not declare %s: %v", code, tool.ExitCodes)
					}
				}
			}
		}
		const aBody = "package pkg\n\nimport \"fmt\"\n\ntype T struct{}\n\nfunc A() {\n\tfmt.Println()\n}\n\nfunc B() {\n}\n"
		cases := []struct {
			name       string
			change     func(write func(string, string), git func(...string))
			exit       int
			stdoutHas  string
			stderrHas  []string
			stdoutNone bool
			base       string // default HEAD
			where      string // "" the cookbook repo, "notrepo", "unborn"
		}{
			{"no-changes", func(func(string, string), func(...string)) {}, 0, "", []string{"no changes"}, true, "", ""},
			{"deletion-only", func(w func(string, string), _ func(...string)) { w("pkg/a.go", aBody) }, 3, "",
				[]string{"deletion-only hunk in pkg/a.go", "none could be queried"}, true, "", ""},
			{"deleted-file", func(_ func(string, string), g func(...string)) { g("rm", "-q", "util.py") }, 3, "",
				[]string{"deleted file util.py: not queried", "none could be queried"}, true, "", ""},
			{"untracked-file", func(w func(string, string), _ func(...string)) { w("new.py", "def f():\n    pass\n") }, 3, "",
				[]string{"untracked file new.py: not queried", "none could be queried"}, true, "", ""},
			// A pure rename must not print nothing: the old path is a deleted file and the new path is queried whole.
			{"pure-rename", func(_ func(string, string), g func(...string)) { g("mv", "web/lib.ts", "web/lib2.ts") }, 0, `"path": "web/lib2.ts"`,
				[]string{"deleted file web/lib.ts: not queried"}, false, "", ""},
			{"edit-and-delete", func(w func(string, string), g func(...string)) {
				w("web/lib.ts", "export function add(a: number, b: number): number {\n  return b + a;\n}\n")
				g("rm", "-q", "util.py")
			}, 0, `"path": "web/lib.ts"`, []string{"deleted file util.py: not queried"}, false, "", ""},
			{"non-ascii-and-dash-paths", func(w func(string, string), g func(...string)) {
				w("\u00e9.py", "def e():\n    return 1\n")
				w("-x.py", "def x():\n    return 1\n")
				g("add", "--", "\u00e9.py", "-x.py")
				g("commit", "-q", "-m", "more")
				w("\u00e9.py", "def e():\n    return 2\n")
				w("-x.py", "def x():\n    return 2\n")
			}, 0, "\"path\": \"\u00e9.py\"", nil, false, "", ""},
			// CH-D3: git's own failure must not read as "no changes".
			// Run from a subdirectory, root changes are still found and named.
			{name: "subdir-untracked-root-file", change: func(w func(string, string), _ func(...string)) { w("rootnew.py", "def f():\n    pass\n") },
				exit: 3, stderrHas: []string{"untracked file rootnew.py: not queried", "none could be queried"}, stdoutNone: true, where: "subdir"},
			{name: "subdir-root-edit", change: func(w func(string, string), _ func(...string)) {
				w("web/lib.ts", "export function add(a: number, b: number): number {\n  return b + a;\n}\n")
			}, exit: 0, stdoutHas: `"path": "web/lib.ts"`, where: "subdir"},
			// A change with no line hunk (mode only, an empty file) is named, never "no changes".
			{name: "mode-only", change: func(_ func(string, string), g func(...string)) {
				g("config", "core.fileMode", "false")
				g("update-index", "--chmod=+x", "util.py")
			}, exit: 3, stderrHas: []string{"no changed lines", "none could be queried"}, stdoutNone: true},
			{name: "empty-file-deleted", change: func(w func(string, string), g func(...string)) {
				w("empty.py", "")
				g("add", "empty.py")
				g("commit", "-q", "-m", "empty")
				g("rm", "-q", "empty.py")
			}, exit: 3, stderrHas: []string{"no changed lines", "none could be queried"}, stdoutNone: true},
			// A textconv driver must not shift the queried lines.
			{name: "textconv-driver", change: func(w func(string, string), g func(...string)) {
				w(".gitattributes", "*.py diff=up\n")
				g("config", "diff.up.textconv", "awk 'BEGIN { for (i = 0; i < 7; i++) print \"x\" } { print }'")
				g("add", ".gitattributes")
				g("commit", "-q", "-m", "attrs")
				w("util.py", "def helper(x):\n    # identity\n    return x + 0\n")
			}, exit: 0, stdoutHas: `"status": "found"`},
			// A no-hunk block before an edited file is still named.
			{name: "mode-only-then-edit", change: func(w func(string, string), g func(...string)) {
				g("config", "core.fileMode", "false")
				g("update-index", "--chmod=+x", "util.py")
				w("web/lib.ts", "export function add(a: number, b: number): number {\n  return b + a;\n}\n")
			}, exit: 0, stdoutHas: `"path": "web/lib.ts"`, stderrHas: []string{"no changed lines: diff --git a/util.py b/util.py"}},
			// A user's diff.submodule setting must not hide a submodule change.
			{name: "submodule-log-config", change: func(w func(string, string), g func(...string)) {
				g("init", "-q", "subsrc")
				w("subsrc/f.txt", "a\n")
				g("-C", "subsrc", "add", "f.txt")
				g("-C", "subsrc", "commit", "-q", "-m", "s")
				w(".git/info/exclude", "subsrc\n")
				g("-c", "protocol.file.allow=always", "submodule", "add", "-q", "./subsrc", "mod")
				g("commit", "-q", "-m", "sub")
				w("mod/f.txt", "b\n")
				g("config", "diff.submodule", "log")
			}, exit: 1, stdoutHas: `"path": "mod"`},
			// A failed sed must not read as "no changes", with or without untracked files.
			{name: "sed-fails-with-untracked", change: func(w func(string, string), _ func(...string)) {
				w("new.py", "def f():\n    pass\n")
			}, exit: 2, stderrHas: []string{"sed failed"}, stdoutNone: true, where: "sedfail"},
			{name: "sed-fails", change: func(w func(string, string), _ func(...string)) {
				w("web/lib.ts", "export function add(a: number, b: number): number {\n  return b + a;\n}\n")
			}, exit: 2, stderrHas: []string{"sed failed"}, stdoutNone: true, where: "sedfail"},
			// A failed awk must not read as "no changes".
			{name: "awk-fails", change: func(w func(string, string), _ func(...string)) {
				w("web/lib.ts", "export function add(a: number, b: number): number {\n  return b + a;\n}\n")
			}, exit: 2, stderrHas: []string{"awk failed"}, stdoutNone: true, where: "awkfail"},
			{name: "bad-revision", change: func(func(string, string), func(...string)) {}, exit: 2, stderrHas: []string{"not a commit"}, stdoutNone: true, base: "no-such-rev"},
			{name: "not-a-repo", change: func(func(string, string), func(...string)) {}, exit: 2, stderrHas: []string{"not a commit"}, stdoutNone: true, where: "notrepo"},
			{name: "unborn-head", change: func(func(string, string), func(...string)) {}, exit: 2, stderrHas: []string{"not a commit"}, stdoutNone: true, where: "unborn"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				dir, write, git := cookbookBase(t)
				switch c.where {
				case "notrepo", "unborn":
					dir = t.TempDir()
					t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
					if c.where == "unborn" {
						if _, e, code := runIn(dir, "git", "init", "-q"); code != 0 {
							t.Fatalf("git init: %s", e)
						}
					}
				default:
					c.change(write, git)
				}
				runDir := dir
				switch c.where {
				case "subdir":
					runDir = filepath.Join(dir, "pkg")
				case "awkfail", "sedfail":
					shim := t.TempDir()
					if err := os.WriteFile(filepath.Join(shim, strings.TrimSuffix(c.where, "fail")), []byte("#!/bin/sh\nexit 2\n"), 0o755); err != nil {
						t.Fatal(err)
					}
					t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
				}
				base := c.base
				if base == "" {
					base = "HEAD"
				}
				out, errOut, code := runIn(runDir, "sh", "-c", script, "fathom-lang-diff", base)
				if code != c.exit {
					t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", code, c.exit, out, errOut)
				}
				if c.stdoutNone && out != "" {
					t.Errorf("stdout should be empty, got %q", out)
				}
				if c.exit == 2 && strings.Contains(errOut, "no changes") {
					t.Errorf("a git failure printed %q: %q", "no changes", errOut)
				}
				if c.stdoutHas != "" && !strings.Contains(out, c.stdoutHas) {
					t.Errorf("stdout lacks %q: %s", c.stdoutHas, out)
				}
				for _, h := range c.stderrHas {
					if !strings.Contains(errOut, h) {
						t.Errorf("stderr lacks %q: %q", h, errOut)
					}
				}
				if c.name == "non-ascii-and-dash-paths" {
					d := decodeAt(t, out)
					if len(d.Queries) != 2 {
						t.Fatalf("want 2 queries, got %+v", d.Queries)
					}
					for _, q := range d.Queries {
						if q.Status != "found" {
							t.Errorf("%s: status %s, want found", q.Path, q.Status)
						}
					}
				}
			})
		}
	})

	// A flag-like value is data to the tools that take paths: the template puts "--" before it. Each placeholder
	// must follow a literal "--", or be the value of --rules, or be the argument of the script (which rejects a
	// leading dash itself).
	t.Run("tools-put-dashdash-before-values", func(t *testing.T) {
		for _, tool := range tools.Tools {
			script := len(tool.Command) > 1 && tool.Command[0] == "sh" && tool.Command[1] == "-c"
			dashdash := false
			for i, el := range tool.Command {
				if el == "--" {
					dashdash = true
				}
				if placeholder.MatchString(el) && !dashdash && !script && !(i > 0 && tool.Command[i-1] == "--rules") {
					t.Errorf("tool %s: placeholder %s at %d is not after a literal -- element: %v", tool.Name, el, i, tool.Command)
				}
			}
		}
	})
	// The flag-parsing claim itself, on the binary.
	t.Run("tools-stop-flag-parsing", func(t *testing.T) {
		out, _, code := runIn(root, "fathom-lang", "outline", "--", "-not-a-flag.py")
		if code == 2 || !strings.Contains(out, "-not-a-flag.py") {
			t.Errorf("fathom-lang outline -- -not-a-flag.py: exit %d, %q (want the path read as a path, not a flag)", code, out)
		}
	})

	t.Run("guide-is-indexed-and-names-the-tools", func(t *testing.T) {
		idx, err := os.ReadFile(filepath.Join("..", "..", "docs", "use-cases", "README.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(idx), "](library-agent-cookbook.md)") {
			t.Errorf("docs/use-cases/README.md does not link library-agent-cookbook.md")
		}
		guide, _ := os.ReadFile(cookbookDoc)
		if !strings.Contains(string(guide), "examples/lang/agenttools/tools.json") {
			t.Errorf("the cookbook does not point at examples/lang/agenttools/tools.json")
		}
	})
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// checkCookbookRollup: recipe 17. The expectation is independent of the rollup: the importers of pkg are found by
// parsing the fixture's own .go files for an import of the package, and the answer must name exactly their
// packages. The fixture's built-in Go reads provide complete input for this rollup.
func checkCookbookRollup(t *testing.T, root, out string) {
	t.Helper()
	var d compose.RollupReport
	cookbookDecode(t, "rollup", out, &d)
	const (
		module = "example.com/fixture"
		target = module + "/pkg"
	)
	// The oracle parses the fixture's Go imports and walks the importers of pkg in reverse.
	listed, _, _ := runIn(root, "git", "ls-files", "-z", "--", "*.go")
	importers := map[string][]string{} // import path -> importing package import paths
	pkgs := map[string]bool{}
	tests := map[string]bool{}
	fset := token.NewFileSet()
	for _, name := range strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00") {
		if name == "" {
			continue
		}
		dir := module + "/" + path.Dir(name)
		if strings.HasSuffix(name, "_test.go") {
			tests[dir] = true
			continue
		}
		pkgs[dir] = true
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(name)), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range f.Imports {
			ip := strings.Trim(im.Path.Value, `"`)
			importers[ip] = append(importers[ip], dir)
		}
	}
	if len(pkgs) == 0 {
		t.Fatal("the fixture has no Go package")
	}
	seen := map[string]bool{}
	queue := []string{target}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, from := range importers[cur] {
			if !seen[from] {
				seen[from] = true
				queue = append(queue, from)
			}
		}
	}
	var want []string
	for p := range seen {
		want = append(want, "go-package:"+p)
	}
	sort.Strings(want)
	if len(want) < 3 {
		t.Fatalf("the fixture must hold a second-hop dependent of pkg, oracle has %v", want)
	}
	if d.SchemaVersion != 1 || d.Dependents == nil || d.Dependents.Of != "go-package:"+target {
		t.Fatalf("rollup answer has no dependents of pkg: %s", out)
	}
	if !reflect.DeepEqual(d.Dependents.Units, want) {
		t.Errorf("dependents %v, want the transitive closure %v", d.Dependents.Units, want)
	}
	if !d.Dependents.Complete || d.Dependents.IncompleteUnits != 0 {
		t.Errorf("dependents should be complete: %+v", d.Dependents)
	}
	gotPkgs := map[string]bool{}
	goUnits := 0
	for _, u := range d.Units {
		if u.Kind == "go-package" {
			gotPkgs[strings.TrimPrefix(u.ID, "go-package:")] = true
		}
		if u.Kind == "go-package" || u.Kind == "go-module" || u.Kind == "go-test" {
			goUnits++
			if !u.Complete {
				t.Errorf("Go unit %s reads incomplete: %+v", u.ID, u)
			}
		}
	}
	if !reflect.DeepEqual(gotPkgs, pkgs) || goUnits != len(pkgs)+len(tests)+1 {
		t.Errorf("rollup units: packages %v, %d Go units, want packages %v and %d Go units", gotPkgs, goUnits, pkgs, len(pkgs)+len(tests)+1)
	}
}
