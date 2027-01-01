package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/claim"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

var citeGolden = []string{
	"cite", "-root", graphRoot, "-defines", "main.go#main.main", "-defines", "main.go#main.gone",
	"-encloses", "py/a.py#a.<module>:1", "-imports", "main.go=lib", "-imports", "main.go=lib/lib.go",
	"-imports", "lib/lib.go=main.go", "-imports", "ts/index.ts=ts/util.ts", "-imports", "gone.py=py/a.py",
	"-occurs", "main.go:1=main", "-occurs", "gone.py:1=main", "-occurs", "ts/index.ts:1=main",
}

var _ = registerVerbTest(verbTest{
	Name:   "cite",
	Recipe: "cite",
	Cases: map[string]recipeCase{"cite": {0, "cite", "json", func(t *testing.T, out, _ string) {
		var d citeReport
		cookbookDecode(t, "cite", out, &d)
		var got []string
		for _, c := range d.Claims {
			got = append(got, string(c.Kind)+" "+string(c.Answer)+" "+string(c.Ground))
		}
		if want := []string{"defines yes symbol", "encloses yes symbol", "imports yes arc", "imports no absent"}; !slices.Equal(got, want) {
			t.Errorf("cite recipe: %q", got)
		}
	}}, "claim-set": {0, "claim-set", "json", func(t *testing.T, out, _ string) {
		var d claimSetReport
		cookbookDecode(t, "claim-set", out, &d)
		if d.Answer != claim.No || len(d.DecidedBy) != 1 || d.Leaves[d.DecidedBy[0]-1].Subject != "util.py" {
			t.Errorf("claim-set recipe: %s %v", d.Answer, d.DecidedBy)
		}
	}}},
	Schemas: map[string][]verbShape{"cite": {
		{"Cited", append(jsonTags(claim.Claim{}), "answer", "ground", "evidence_line", "ranges", "coverage")},
		{"Coverage", jsonTags(coverage.Record{})},
	}, "claim-set": {
		{"Leaf", append(jsonTags(claim.Claim{}), "leaf", "answer", "ground", "evidence_line", "ranges", "coverage")},
		{"SetRead", jsonTags(claim.SetRead{})},
		{"Coverage", jsonTags(coverage.Record{})},
	}},
	Goldens: []verbGolden{{"cite", citeGolden}, {"claim-set", claimSetGolden}},
})

func runCite(t *testing.T, args ...string) []claim.Cited {
	t.Helper()
	out, errw, code := runCmd(t, append([]string{"cite"}, args...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if err := validator(t, "cite")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	var d citeReport
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	return d.Claims
}

func TestCiteGolden(t *testing.T) {
	out, errw, code := runCmd(t, citeGolden...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	checkGolden(t, "cite.json", []byte(out))
	if again, _, _ := runCmd(t, citeGolden...); again != out {
		t.Error("not byte-equal on rerun")
	}
}

func TestCiteSchemaHoldsNoToVouchedCoverage(t *testing.T) {
	doc := `{"schema_version":1,"claims":[{"kind":"imports","subject":"a.py","target":"b.py","answer":"no","ground":"absent","coverage":{"scope":"file","family":"import","state":"vouched","grounds":[]}}]}`
	check := validator(t, "cite")
	if err := check([]byte(doc)); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"partial", "unvouched"} {
		if check([]byte(strings.Replace(doc, `"vouched"`, `"`+state+`"`, 1))) == nil {
			t.Errorf("the schema accepts no under %s coverage", state)
		}
	}
}

func TestCiteMisuse(t *testing.T) {
	for _, args := range [][]string{
		{}, {"main.go"}, {"-defines", "main.go"}, {"-encloses", "main.go#main.main"}, {"-encloses", "main.go#main.main:0"},
		{"-imports", "main.go"}, {"-imports", "main.go="}, {"-imports", "../main.go=lib"},
		{"-occurs", "main.go=main"}, {"-occurs", "main.go:0=main"}, {"-occurs", "main.go:1="}, {"-occurs", "main.go:1=a.b"},
	} {
		if _, _, code := runCmd(t, append([]string{"cite", "-root", graphRoot}, args...)...); code != 2 {
			t.Errorf("%q: exit %d, want 2", args, code)
		}
	}
}

// The oracle is go/ast on this repository's own packages. A claim that go/ast makes false never reads yes, and one
// it makes true never reads no.
func TestCiteAgreesWithGoAST(t *testing.T) {
	const module = "github.com/geoffmilleraz/fathom/"
	root := filepath.Join("..", "..")
	var files []string
	for _, dir := range []string{"pkg/lang/claim", "pkg/lang/coverage", "pkg/lang/iac"} {
		names, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if !strings.HasSuffix(name, "_test.go") {
				files = append(files, dir+"/"+filepath.Base(name))
			}
		}
	}
	truth := map[claim.Claim]bool{}
	args := []string{"-root", root}
	add := func(c claim.Claim, holds bool) {
		truth[c] = holds
		switch c.Kind {
		case claim.Defines:
			args = append(args, "-defines", c.Subject)
		case claim.Encloses:
			args = append(args, "-encloses", fmt.Sprintf("%s:%d", c.Subject, c.Line))
		case claim.Imports:
			args = append(args, "-imports", c.Subject+"="+c.Target)
		}
	}
	for _, name := range files {
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, filepath.Join(root, filepath.FromSlash(name)), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			address := name + "#" + file.Name.Name + "." + fn.Name.Name
			first, last := set.Position(fn.Pos()).Line, set.Position(fn.End()).Line
			add(claim.Claim{Kind: claim.Defines, Subject: address}, true)
			add(claim.Claim{Kind: claim.Defines, Subject: address + "Gone"}, false)
			add(claim.Claim{Kind: claim.Encloses, Subject: address, Line: last}, true)
			add(claim.Claim{Kind: claim.Encloses, Subject: address, Line: last + 1}, false)
			if first > 1 {
				add(claim.Claim{Kind: claim.Encloses, Subject: address, Line: first - 1}, false)
			}
		}
		imported := map[string]bool{}
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			imported[strings.TrimPrefix(path, module)] = true
		}
		for _, dir := range []string{"pkg/lang", "pkg/lang/coverage", "pkg/lang/deps", "internal/core", "internal/store"} {
			add(claim.Claim{Kind: claim.Imports, Subject: name, Target: dir}, imported[dir])
		}
	}
	counts := map[string]int{}
	for _, c := range runCite(t, args...) {
		holds, ok := truth[c.Claim]
		if !ok {
			t.Errorf("%+v was not asked", c.Claim)
		}
		if c.Answer == claim.Yes && !holds || c.Answer == claim.No && holds {
			t.Errorf("%+v reads %s and go/ast says %v", c.Claim, c.Answer, holds)
		}
		if c.Answer == claim.No && c.Coverage.State != coverage.Vouched {
			t.Errorf("%+v reads no under %s coverage", c.Claim, c.Coverage.State)
		}
		counts[string(c.Kind)+" "+string(c.Answer)]++
	}
	for _, want := range []string{"defines yes", "encloses yes", "imports yes", "imports no"} {
		if counts[want] == 0 {
			t.Errorf("no claim reads %q: %v", want, counts)
		}
	}
	if counts["defines no"]+counts["encloses no"] != 0 {
		t.Errorf("no reading vouches for symbols, and a symbol claim reads no: %v", counts)
	}
}

var policyRoot = filepath.Join("testdata", "lang-policy")

// The inputs of the pass branch: the clean tree has no violation and vouched coverage, and each other tree lacks one.
func TestFactsPolicyFixtureCoverage(t *testing.T) {
	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "use-cases", "lang-policy", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := os.ReadFile(filepath.Join(policyRoot, "no_written_secret.rego"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(guide), "```rego\n"+string(policy)+"```\n") != 1 {
		t.Error("the guide must show the exact no_written_secret fixture once")
	}
	for tree, want := range map[string]struct{ secret, vouched bool }{"clean": {false, true}, "secret": {true, true}, "unread": {false, false}, "json": {false, false}} {
		out, _, _ := runCmd(t, "facts", "-root", filepath.Join(policyRoot, tree))
		var report factsReport
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		secret, vouched := false, len(report.Coverage) > 0
		for _, r := range report.Coverage {
			vouched = vouched && r.Family == "resources" && r.State == coverage.Vouched
		}
		for _, row := range report.Resources {
			if row.Result == nil {
				continue
			}
			for _, r := range row.Result.Resources {
				secret = secret || strings.HasSuffix(r.Type, "/Secret")
			}
		}
		if secret != want.secret || vouched != want.vouched {
			t.Errorf("%s: secret %v, vouched %v", tree, secret, vouched)
		}
	}
}

// opaRun is a run of the policy in OPA. It is bound by digest to every file and every input it read.
type opaRun struct {
	Engine  string            `json:"engine"`
	Files   map[string]string `json:"files"`
	Queries []opaQuery        `json:"queries"`
}

type opaQuery struct {
	Input  string `json:"input_sha256"`
	Query  string `json:"query"`
	Result string `json:"result"`
}

const policyEngine = "opa 1.21.2"

// The policy itself. Only the clean tree has an empty deny set. The answers are those of the recorded run in
// calibration/oracles/lang-library/lp2-79/opa-run.json, and the record holds only while the helper, the policy, the
// trees and what facts reads from them keep their digests. Where opa is installed each answer is also evaluated. Linux CI
// requires the pinned engine, as does recording a new run with -args -update-golden.
func TestFactsPolicyPassesCleanTree(t *testing.T) {
	digest := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	record := filepath.Join("..", "..", "calibration", "oracles", "lang-library", "lp2-79", "opa-run.json")
	helper := filepath.Join("..", "..", "docs", "use-cases", "lang-policy", "verdict.rego")
	policy := filepath.Join(policyRoot, "no_written_secret.rego")
	run := opaRun{Engine: policyEngine, Files: map[string]string{}}
	addFile := func(name, path string) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		run.Files[name] = digest(b)
	}
	addFile("verdict.rego", helper)
	err := filepath.WalkDir(policyRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(policyRoot, path)
		addFile(filepath.ToSlash(name), path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	inputs := map[string][]byte{}
	ask := func(input []byte, query, want string) {
		inputs[digest(input)] = input
		run.Queries = append(run.Queries, opaQuery{digest(input), query, want})
	}
	for _, c := range [][2]string{
		{"clean", `[]`},
		{"secret", `["fail:written-kubernetes-secret"]`},
		{"unread", `["unknown:resource-coverage-not-vouched"]`},
		{"json", `["unknown:resource-coverage-not-vouched"]`},
	} {
		out, _, _ := runCmd(t, "facts", "-root", filepath.Join(policyRoot, c[0]))
		// The policy sees only the sections it reads, so the digest covers all of its input.
		var read struct {
			Coverage  json.RawMessage `json:"coverage"`
			Resources json.RawMessage `json:"resources"`
		}
		if err := json.Unmarshal([]byte(out), &read); err != nil {
			t.Fatal(err)
		}
		input, err := json.Marshal(read)
		if err != nil {
			t.Fatal(err)
		}
		ask(input, "data.no_written_secret.deny", c[1])
	}
	const vouched = `[{"family": "a", "state": "vouched"}]`
	for _, c := range [][2]string{
		{`[], {"a"}, ` + vouched, "pass:cited-families-vouched"},
		{`set(), {"a"}, ` + vouched, "pass:cited-families-vouched"},
		{`["v", "w"], {"a"}, ` + vouched, "fail:v"},
		{`{"v", "w"}, {"a"}, ` + vouched, "fail:v"},
		{`"v", {"a"}, ` + vouched, "unknown:invalid-violations"},
		{`[], set(), []`, "unknown:r"},
		{`[], {"a"}, []`, "unknown:r"},
		{`[], {"a", "b"}, ` + vouched, "unknown:r"},
		{`[], {"a"}, [{"family": "a", "state": "vouched"}, {"family": "a", "state": "partial"}]`, "unknown:r"},
		{`[], {"a"}, [{"family": "a", "state": "vouched"}, {"family": "b", "state": "vouched"}]`, "unknown:r"},
		{`[], {"a"}, [{"family": "a", "state": "vouched"}, {"state": "vouched"}]`, "unknown:r"},
	} {
		ask([]byte("{}"), `concat(":", [x | some k in ["verdict", "reason"]; x := data.fathom.verdict.assess_cited(`+c[0]+`, "r")[k]])`, c[1])
	}
	for _, c := range [][2]string{{`[]`, "unknown:r"}, {`["v"]`, "fail:v"}, {`{"v"}`, "fail:v"}, {`"v"`, "unknown:invalid-violations"}} {
		ask([]byte("{}"), `concat(":", [x | some k in ["verdict", "reason"]; x := data.fathom.verdict.assess(`+c[0]+`, "r")[k]])`, c[1])
	}

	opa, missing := exec.LookPath("opa")
	if *updateGolden || os.Getenv("FATHOM_REQUIRE_PINNED_OPA") == "1" {
		if missing != nil {
			t.Fatalf("policy evaluation requires %s on PATH: %v", policyEngine, missing)
		}
		version, err := exec.Command(opa, "version").Output()
		if err != nil || !slices.Contains(strings.Split(string(version), "\n"), "Version: "+strings.TrimPrefix(policyEngine, "opa ")) {
			t.Fatalf("policy evaluation requires %s, got %q (%v)", policyEngine, version, err)
		}
	}
	if missing == nil {
		for _, q := range run.Queries {
			cmd := exec.Command(opa, "eval", "--format", "raw", "--stdin-input", "--data", helper, "--data", policy, q.Query)
			cmd.Stdin = bytes.NewReader(inputs[q.Input])
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("opa: %v", err)
			}
			if got := strings.TrimSpace(string(out)); got != q.Result {
				t.Errorf("%s is %q in opa, want %q", q.Query, got, q.Result)
			}
		}
	}
	var got bytes.Buffer
	enc := json.NewEncoder(&got)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(run); err != nil {
		t.Fatal(err)
	}
	if *updateGolden && !t.Failed() {
		if err := os.WriteFile(record, got.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("the recorded OPA run does not cover the policy, the trees or the answers of this change. Record it again with %s on PATH and -args -update-golden.\n%s", policyEngine, got.String())
	}
}

// An occurs claim says no about a missing file or line only from a tree that was read whole.
func TestCiteOccursReadsOnlyWhatIsThere(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pkg/a.py", "match = 1\r\n# match\r\ntype = f\"{match}\"\r\n")
	write("cr.py", "a = 1\rb = 2\n")
	write("bad.py", "def (:\n")
	write("bad.go", "package a\nfunc {\n")
	write("s.go", "package a\nvar v = \"\\tfoo\"\n")
	if err := os.Mkdir(filepath.Join(root, "submodule"), 0o755); err != nil {
		t.Fatal(err)
	}
	answers := func(claims ...string) []string {
		args := []string{"-root", root}
		for _, c := range claims {
			args = append(args, "-occurs", c)
		}
		var out []string
		for _, c := range runCite(t, args...) {
			out = append(out, c.Subject+":"+strconv.Itoa(c.Line)+" "+string(c.Answer)+" "+string(c.Ground))
		}
		return out
	}
	got := answers("pkg/a.py:1=match", "pkg/a.py:2=match", "pkg/a.py:3=match", "pkg/a.py:3=type", "pkg/a.py:4=match",
		"pkg/A.py:1=match", "pkg/gone.py:1=match", "no/dir.py:1=match", "submodule/x.py:1=x", "cr.py:1=a", "bad.py:1=x",
		"bad.go:1=a", "s.go:2=foo", "a.rb:1=x")
	// A file system that folds case resolves pkg/A.py, so its absence is not shown there.
	folded := "pkg/A.py:1 no no-file"
	if _, err := os.Lstat(filepath.Join(root, "pkg", "A.py")); err == nil {
		folded = "pkg/A.py:1 unknown unread-file"
	}
	want := []string{
		"a.rb:1 unknown unmeasured-language", "bad.go:1 unknown unread-file", "bad.py:1 unknown unread-file",
		"cr.py:1 unknown unread-file", "no/dir.py:1 no no-file", folded, "pkg/a.py:1 yes written",
		"pkg/a.py:2 no comment-or-string", "pkg/a.py:3 yes written", "pkg/a.py:3 yes written", "pkg/a.py:4 no no-line",
		"pkg/gone.py:1 no no-file", "s.go:2 no comment-or-string", "submodule/x.py:1 unknown unread-file",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	write(".git/info/sparse-checkout", "/pkg/\n")
	if got := answers("pkg/gone.py:1=match"); !slices.Equal(got, []string{"pkg/gone.py:1 unknown unread-file"}) {
		t.Errorf("sparse checkout: %q", got)
	}
}

var claimSetGolden = []string{"cite", "-root", graphRoot, "-claims", "testdata/claim-set.json"}

func TestCiteClaimSetGolden(t *testing.T) {
	out, errw, code := runCmd(t, claimSetGolden...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if err := validator(t, "claim-set")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "claim-set-answer.json", []byte(out))
	if again, _, _ := runCmd(t, claimSetGolden...); again != out {
		t.Error("not byte-equal on rerun")
	}
}

func TestCiteClaimSetReadsSetsWhole(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("src/a.go", "package a\n")
	doc := filepath.Join(t.TempDir(), "claims.json")
	ask := func(under, suffix string) claimSetReport {
		t.Helper()
		text := fmt.Sprintf(`{"schema_version":1,"sets":{"s":{"under":%q,"suffix":%q}},"claim":{"forall":{"set":"s","claim":{"kind":"occurs","line":1,"name":"a"}}}}`, under, suffix)
		if err := os.WriteFile(doc, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		out, errw, code := runCmd(t, "cite", "-root", root, "-claims", doc)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errw)
		}
		var d claimSetReport
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	check := func(label, under, suffix string, want claim.Answer, whole, empty bool) {
		t.Helper()
		d := ask(under, suffix)
		if d.Answer != want || d.Sets[0].Whole != whole || d.Sets[0].Empty != empty {
			t.Errorf("%s: %s %+v", label, d.Answer, d.Sets)
		}
	}
	check("whole", "src", ".go", claim.Yes, true, false)
	check("empty", "src", ".py", claim.Yes, true, true)
	check("missing", "gone", "", claim.Unknown, false, false)
	check("other case", "SRC", "", claim.Unknown, false, false)
	if err := os.Mkdir(filepath.Join(root, "src", "module"), 0o755); err != nil {
		t.Fatal(err)
	}
	check("empty folder", "src", ".go", claim.Unknown, false, false)
	write("src/b.go", "package b\n")
	check("counterexample", "src", ".go", claim.No, false, false)
}

func TestCiteClaimSetRefusals(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "claims.json")
	if err := os.WriteFile(doc, []byte(`{"schema_version":1,"claim":{"kind":"policy"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"cite", "-claims", doc},
		{"cite", "-claims", doc, "-defines", "a.go#a.F"},
	} {
		if out, _, code := runCmd(t, args...); code != 2 || out != "" {
			t.Errorf("%q: exit %d, %q", args[2:], code, out)
		}
	}
}

func TestCiteInterruptedReadsDoNotPublishClaims(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.py", "def work(): pass\n")
	for _, args := range [][]string{
		{"-defines", "main.py#main.work"},
		{"-encloses", "main.py#main.work:1"},
		{"-imports", "main.py=util.py"},
		{"-occurs", "main.py:1=work"},
		{"-defines", "gone.py#gone.work"},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var out, stderr bytes.Buffer
		err := cmdCite(ctx, append([]string{"-root", root}, args...), nil, &out, &stderr)
		if !errors.Is(err, context.Canceled) || out.Len() != 0 {
			t.Errorf("%v: canceled request returned %v and published %d bytes", args, err, out.Len())
		}
	}
}

// Seed the answers from the declarations and direct imports written below.
// No reader output supplies the truth table. In particular a different line
// in the same file is not part of work, even when a larger symbol owns it.
func TestCiteSeededLanguageClaims(t *testing.T) {
	root := t.TempDir()
	write(t, root, "helper.py", "value = 1\n")
	write(t, root, "helper.ts", "export const value = 1;\n")
	args := []string{"-root", root}
	want := map[claim.Claim]claim.Answer{}
	for _, tc := range []struct {
		path, key, text string
		body, outside   int
		helper          string
	}{
		{"sample.py", "sample.work", "import helper\n\ndef work():\n    return helper.value\n\nunrelated = 2\n", 4, 6, "helper.py"},
		{"sample.ts", "sample.work", "import { value } from \"./helper\";\n\nexport function work() {\n    return value;\n}\n\nexport const unrelated = 2;\n", 4, 7, "helper.ts"},
		{"Sample.java", "Sample.Sample.work", "class Sample {\n    int work() {\n        return 1;\n    }\n    int unrelated = 2;\n}\n", 3, 5, ""},
		{"sample.rs", "sample.work", "pub fn work() -> i32 {\n    1\n}\n\nconst UNRELATED: i32 = 2;\n", 2, 5, ""},
	} {
		write(t, root, tc.path, tc.text)
		address := tc.path + "#" + tc.key
		args = append(args, "-defines", address, "-defines", address+"Gone",
			"-encloses", fmt.Sprintf("%s:%d", address, tc.body),
			"-encloses", fmt.Sprintf("%s:%d", address, tc.outside))
		want[claim.Claim{Kind: claim.Defines, Subject: address}] = claim.Yes
		want[claim.Claim{Kind: claim.Defines, Subject: address + "Gone"}] = claim.Unknown
		want[claim.Claim{Kind: claim.Encloses, Subject: address, Line: tc.body}] = claim.Yes
		want[claim.Claim{Kind: claim.Encloses, Subject: address, Line: tc.outside}] = claim.Unknown
		if tc.helper != "" {
			// Both targets exist. Only one is imported.
			other := "unrelated" + filepath.Ext(tc.path)
			write(t, root, other, "")
			args = append(args, "-imports", tc.path+"="+tc.helper, "-imports", tc.path+"="+other)
			want[claim.Claim{Kind: claim.Imports, Subject: tc.path, Target: tc.helper}] = claim.Yes
			want[claim.Claim{Kind: claim.Imports, Subject: tc.path, Target: other}] = claim.No
		}
	}
	for _, c := range runCite(t, args...) {
		if answer, ok := want[c.Claim]; !ok || answer != c.Answer || (c.Answer == claim.No && c.Coverage.State != coverage.Vouched) {
			t.Errorf("%+v: got %s under %s, want %s", c.Claim, c.Answer, c.Coverage.State, answer)
		}
		delete(want, c.Claim)
	}
	if len(want) != 0 {
		t.Errorf("unanswered claims: %v", want)
	}
}
