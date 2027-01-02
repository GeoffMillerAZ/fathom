package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestFactsComposesTheSourceViews(t *testing.T) {
	root := t.TempDir()
	const chartTemplate = "chart/templates/compose.yaml"
	sources := map[string]string{
		"Dockerfile":                     "FROM registry.example/base:latest\n",
		"dockerfiles/Dockerfile.authors": "FROM scratch\nCOPY authors.txt /authors.txt\n",
		"dockerfiles/authors.txt":        "fixture\n",
		"compose.yaml":                   "include: [extra.yaml]\nservices: {}\n",
		"extra.yaml":                     "services:\n  worker:\n    image: alpine:3\n",
		"entry.py":                       "import utility\n",
		"utility.py":                     "value = 1\n",
		"data.json":                      `{"title":"fixture"}`,
		"chart/Chart.yaml":               "apiVersion: v2\nname: chart\nversion: 0.1.0\n",
		chartTemplate:                    "services:\n  app:\n    image: {{ .Values.image }}\n",
		"bucket.tf":                      "resource \"aws_s3_bucket\" \"example\" { force_destroy = false }\n",
		"pod.yaml": `apiVersion: v1
kind: Pod
metadata:
  name: fixture
spec:
  containers:
    - name: app
      image: registry.example/base:v1
      securityContext: {privileged: false}
      env:
        - name: APPLICATION_SETTING
          value: withheld-payload-canary
`,
		".github/workflows/check.yaml": `name: Check
on: push
permissions:
  contents: write
  packages: unsupported-value
jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: echo withheld-workflow-source-canary
`,
	}
	for name, source := range sources {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, extra string
	}{
		{"default", ""},
		{"values", "-values"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"-root", root}
			if tc.extra != "" {
				args = append(args, tc.extra)
			}
			wire, stderr, code := runCmd(t, append([]string{"facts"}, args...)...)
			if code != 0 || stderr != "" {
				t.Fatalf("facts exit %d: %s", code, stderr)
			}
			if strings.Contains(wire, "withheld-payload-canary") || strings.Contains(wire, "withheld-workflow-source-canary") {
				t.Fatal("facts contained a withheld source value")
			}
			if err := validator(t, "facts")([]byte(wire)); err != nil {
				t.Fatal(err)
			}
			var got factsReport
			if err := json.Unmarshal([]byte(wire), &got); err != nil {
				t.Fatal(err)
			}
			if got.SchemaVersion != 1 || len(got.Files) != len(sources) || len(got.Resources) != 2 ||
				len(got.Inventory) == 0 || len(got.Dependencies) == 0 || got.DeferredLinks == 0 {
				t.Fatalf("incomplete union: %s", wire)
			}
			assertAdmittedFacts(t, root, got.Files[0], ".github/workflows/check.yaml")
			assertAdmittedFacts(t, root, got.Files[1], "Dockerfile")
			assertFactsCapabilities(t, got.Files)
			assertFactsSection(t, "inputs", got.Inventory, "inventory", "-root", root)
			assertFactsLinks(t, root, got.Links, got.DeferredLinks)
			assertFactsSection(t, "files", got.Resources, append(append([]string{"resources"}, args...), "bucket.tf", "pod.yaml")...)
			paths := make([]string, 0, len(sources))
			for path := range sources {
				paths = append(paths, path)
			}
			slices.Sort(paths)
			assertFactsDependencies(t, root, paths, got.Dependencies)
			if !slices.ContainsFunc(got.Dependencies, func(file deps.FileDeps) bool {
				return file.Path == "data.json" && file.Dialect == "json" && !file.Complete &&
					slices.Equal(file.CompleteKinds, []deps.Kind{deps.KindEmbed, deps.KindImport})
			}) {
				t.Fatal("facts omitted the scoped JSON dependency evidence")
			}
			var document map[string]json.RawMessage
			if err := json.Unmarshal([]byte(wire), &document); err != nil {
				t.Fatal(err)
			}
			if _, exists := document["checks"]; exists {
				t.Fatal("facts reported a syntax section before the check view landed")
			}
			want := []factState{{Name: "checks", State: "unmeasured", Reason: "syntax-check-view-not-published"}}
			if !reflect.DeepEqual(got.UnavailableSections, want) {
				t.Fatalf("unavailable sections = %+v", got.UnavailableSections)
			}
			for _, file := range got.Dependencies {
				if file.Trusted || (!file.Measured && file.Complete) {
					t.Errorf("facts asserted dependency trust for %s", file.Path)
				}
			}
		})
	}
}

func assertAdmittedFacts(t *testing.T, root string, file factsFile, name string) {
	t.Helper()
	out, stderr, code := runCmd(t, "extract", "-root", root, name)
	if code != 0 || stderr != "" {
		t.Fatalf("extract exit %d: %s", code, stderr)
	}
	var report struct{ Files []fileResult }
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Files) != 1 || report.Files[0].Result == nil {
		t.Fatalf("missing source result: %s (%v)", out, err)
	}
	var want []lang.Fact
	for _, fact := range report.Files[0].Result.Facts {
		switch fact.Key {
		case "gha.workflow.permissions", "gha.workflow.permissions.contents.grant", "gha.uses.pin_class", "gha.uses.reference",
			"gha.workflow.trigger", "gha.checkout.persist", "gha.checkout.ref",
			"image.registry", "image.repository", "image.tag", "image.digest", "image.pin_class", "image.value_class":
			want = append(want, fact)
		}
	}
	if len(want) == 0 || file.Path != name || !reflect.DeepEqual(file.Facts, want) {
		t.Fatalf("%s admitted facts differ: %+v", name, file.Facts)
	}
	if name == "Dockerfile" {
		return
	}
	var wantGaps []factsUnknown
	for _, unknown := range report.Files[0].Result.Unresolved {
		if unknown.Edge == "gha.workflow.permissions" || unknown.Edge == "gha.uses.pin_class" {
			wantGaps = append(wantGaps, factsUnknown{unknown.From, unknown.Edge, unknown.Reason, unknown.Line})
		}
	}
	if len(wantGaps) != 2 || !reflect.DeepEqual(file.Unresolved, wantGaps) {
		t.Fatalf("%s admitted gaps differ: %+v, want %+v", name, file.Unresolved, wantGaps)
	}
}

func assertFactsDependencies(t *testing.T, root string, paths []string, got []deps.FileDeps) {
	t.Helper()
	out, stderr, code := runCmd(t, append([]string{"deps", "-root", root}, paths...)...)
	if code != 0 || stderr != "" {
		t.Fatalf("deps exit %d: %s", code, stderr)
	}
	var source struct{ Files []deps.FileDeps }
	if err := json.Unmarshal([]byte(out), &source); err != nil {
		t.Fatal(err)
	}
	want := slices.DeleteFunc(source.Files, func(file deps.FileDeps) bool { return file.Dialect == "" })
	if !slices.ContainsFunc(want, func(file deps.FileDeps) bool {
		return file.Path == "dockerfiles/Dockerfile.authors" && file.Dialect == "dockerfile"
	}) {
		t.Fatal("independent witness lacks the Dockerfile suffix path")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("facts dependencies differ from the complete source set: got %+v, want %+v", got, want)
	}
}

func assertFactsCapabilities(t *testing.T, files []factsFile) {
	t.Helper()
	out, stderr, code := runCmd(t, "capabilities")
	var matrix lang.CapabilityMatrix
	if err := json.Unmarshal([]byte(out), &matrix); err != nil || code != 0 || stderr != "" {
		t.Fatalf("capabilities exit %d: %s (%v)", code, stderr, err)
	}
	for _, file := range files {
		states := []factState{}
		for _, dialect := range matrix.Dialects {
			if dialect.ID == file.Dialect {
				for _, fact := range dialect.Capabilities {
					states = append(states, factState{fact.Name, fact.State, fact.Reason})
				}
			}
		}
		if !reflect.DeepEqual(file.Capabilities, states) {
			t.Errorf("capability states for %s differ from the source view", file.Path)
		}
	}
}

func assertFactsLinks(t *testing.T, root string, got []view.Link, deferred int) {
	t.Helper()
	out, stderr, code := runCmd(t, "links", "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("links exit %d: %s", code, stderr)
	}
	var source linksReport
	if err := json.Unmarshal([]byte(out), &source); err != nil {
		t.Fatal(err)
	}
	unknowns := []view.Link{}
	for _, row := range source.Links {
		if row.Status == "unknown" {
			unknowns = append(unknowns, row)
		}
	}
	if !reflect.DeepEqual(got, unknowns) || deferred != len(source.Links)-len(unknowns) {
		t.Fatalf("exact link disclosure differs: %+v (%d deferred)", got, deferred)
	}
}

func assertFactsSection(t *testing.T, field string, got any, args ...string) {
	t.Helper()
	out, stderr, code := runCmd(t, args...)
	if code != 0 || stderr != "" {
		t.Fatalf("%s exit %d: %s", args[0], code, stderr)
	}
	var source map[string]any
	if err := json.Unmarshal([]byte(out), &source); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var section any
	if err := json.Unmarshal(raw, &section); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(section, source[field]) {
		expected, _ := json.Marshal(source[field])
		t.Fatalf("facts %s section differs from %s: %s want: %s", field, args[0], raw, expected)
	}
}

func TestFactsGuideExamplesMatchProofFixtures(t *testing.T) {
	base := filepath.Join("..", "..")
	guide, err := os.ReadFile(filepath.Join(base, "docs", "use-cases", "lang-policy", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"images_pinned", "limited_workflow_token", "allowed_base_registry"} {
		fixture, err := os.ReadFile(filepath.Join(base, "calibration", "oracles", "lang-library", "lx46-facts", "policy", name+".rego"))
		if err != nil {
			t.Fatal(err)
		}
		block := append([]byte("```rego\n"), fixture...)
		block = append(block, []byte("```\n")...)
		if bytes.Count(guide, block) != 1 {
			t.Errorf("guide must show the exact %s proof fixture once", name)
		}
	}
}

func TestFactsDeclaredVersions(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module x\n\ngo 1.22\n")
	write(t, root, ".python-version", "3.12\n")
	write(t, root, "a.csproj", "<Project><PropertyGroup><LangVersion>12</LangVersion></PropertyGroup></Project>")
	write(t, root, "main.tf", "locals {}\n")
	write(t, root, ".terraform.lock.hcl", "provider \"registry.example/a/b\" {\n  version = \"1.2.0\"\n}\n")
	wire, stderr, code := runCmd(t, "facts", "-root", root)
	// The two dot files have no single dialect, which facts reports as a skip.
	if code != 1 {
		t.Fatalf("facts exit %d: %s", code, stderr)
	}
	if err := validator(t, "facts")([]byte(wire)); err != nil {
		t.Fatalf("document does not validate: %v", err)
	}
	var report factsReport
	if err := json.Unmarshal([]byte(wire), &report); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	support := map[string]string{}
	for _, row := range report.DeclaredVersions {
		support[row.Path] = row.Support
		got = append(got, row.Path+" "+row.Constraint+row.Reason)
	}
	want := []string{"a.csproj 12", "go.mod 1.22", ".python-version 3.12", " undeclared", ".terraform.lock.hcl 1.2.0"}
	if !slices.Equal(got, want) {
		t.Fatalf("declared versions %q, want %q", got, want)
	}
	// Check individual ranges even when the overall table remains unmeasured.
	if support["a.csproj"] != "proven" || support["go.mod"] != "proven" || support[".python-version"] != "proven" {
		t.Fatalf("support %q", support)
	}
}

// LH-2: newer and untested declarations must not inherit a
// neighboring range's grade.
func TestFactsPilotBoundaries(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module x\n\ngo 1.27\n")
	write(t, root, ".python-version", "3.15\n")
	write(t, root, "compose.yaml", "version: \"3.0\"\nservices: {}\n")
	wire, stderr, code := runCmd(t, "facts", "-root", root)
	if code != 0 {
		t.Fatalf("facts exit %d: %s", code, stderr)
	}
	var report factsReport
	if err := json.Unmarshal([]byte(wire), &report); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range report.DeclaredVersions {
		if v.Constraint != "" {
			got[v.Path] = v.Support
		}
	}
	want := map[string]string{"go.mod": "version-unmeasured", ".python-version": "version-unmeasured", "compose.yaml": "version-unmeasured"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("support %v, want %v", got, want)
	}
}

func TestFactsVersionFilesKeepSkips(t *testing.T) {
	reasons := func(files []view.VersionFile) []string {
		out := []string{}
		for _, row := range view.ReadDeclaredVersions(files) {
			out = append(out, row.Reason)
		}
		return slices.Compact(out)
	}
	limit := []linkSkip{{Path: ".", Reason: "inventory-limit", Subtree: true}}
	if got := reasons(versionFiles(nil, nil, limit, defaultTreeLimits())); !slices.Equal(got, []string{"incomplete-tree"}) {
		t.Errorf("a truncated inventory read %q", got)
	}
	vcs := []linkSkip{{Path: ".git", Reason: "vcs-metadata", Subtree: true}}
	if got := reasons(versionFiles(nil, nil, vcs, defaultTreeLimits())); len(got) != 0 {
		t.Errorf("version control metadata read %q", got)
	}
}

func TestFactsEmptyTreeAndUsage(t *testing.T) {
	wire, stderr, code := runCmd(t, "facts", "-root", t.TempDir())
	if code != 0 || stderr != "" {
		t.Fatalf("empty tree exit %d: %s", code, stderr)
	}
	if err := validator(t, "facts")([]byte(wire)); err != nil {
		t.Fatalf("empty document does not validate: %v", err)
	}
	if out, _, code := runCmd(t, "facts", "-h"); code != 0 || !strings.Contains(out, "facts [-root DIR] [-values]") {
		t.Fatalf("facts help exit %d: %s", code, out)
	}
	if _, _, code := runCmd(t, "facts", "-trust-unmeasured", "go"); code != 2 {
		t.Fatalf("facts accepted a trust override with exit %d", code)
	}
}

func TestFactsKeepsDependenciesWhenOneTreePathIsRefused(t *testing.T) {
	const refusedPath = "notes\u0085.txt"
	root := t.TempDir()
	write(t, root, "entry.py", "import utility\n")
	write(t, root, "utility.py", "def sample():\n    return 1\n")
	write(t, root, refusedPath, "an unrelated note\n")
	write(t, root, "dockerfiles/Dockerfile.authors", "FROM scratch\nCOPY source.txt /readme.txt\n")
	write(t, root, "source.txt", "a Docker source\n")
	for _, args := range [][]string{{"facts", "-root", root}, {"facts", "-root", root, "-values"}} {
		wire, stderr, code := runCmd(t, args...)
		if code != 1 || !strings.Contains(stderr, "facts tree read incomplete") {
			t.Fatalf("facts %v exit %d, stderr %q", args[3:], code, stderr)
		}
		var report factsReport
		if err := json.Unmarshal([]byte(wire), &report); err != nil {
			t.Fatal(err)
		}
		assertFactsDependencies(t, root, []string{"entry.py", "utility.py", "dockerfiles/Dockerfile.authors"}, report.Dependencies)
		if !slices.Contains(report.Skipped, linkSkip{Path: refusedPath, Reason: "dependency-input-refused"}) {
			t.Fatalf("facts %v did not disclose the dependency path refusal: %+v", args[3:], report.Skipped)
		}
		if slices.Contains(report.Skipped, linkSkip{Path: ".", Reason: "dependency-read-incomplete", Subtree: true}) {
			t.Fatal("the individual refusal was reported as an incomplete dependency batch")
		}
	}
}

func TestFactsAdmitsScriptExpressions(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "workflows", "check.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	source := "on: issues\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo withheld-script-canary ${{ github.event.issue.title }}\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runCmd(t, "facts", "-root", root)
	if code != 0 || stderr != "" || strings.Contains(out, "withheld-script-canary") {
		t.Fatalf("facts exit %d: %s%s", code, stderr, out)
	}
	var report factsReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Files) != 1 {
		t.Fatalf("facts report: %s (%v)", out, err)
	}
	if !slices.ContainsFunc(report.Files[0].Facts, func(fact lang.Fact) bool {
		return fact.Key == "gha.script.expression" && fact.Line == 6 && fact.Value == "untrusted:github.event.issue.title"
	}) {
		t.Fatalf("no script expression fact: %+v", report.Files[0].Facts)
	}
}

func TestFactsAdmitsTriggersAndCheckouts(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "workflows", "check.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	source := "on: workflow_run\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n        with:\n          persist-credentials: false\n          ref: withheld-ref-canary\n      - uses: actions/checkout@v4\n        with: ${{ fromJSON(vars.WITH) }}\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"facts", "extract"} {
		args := []string{verb, "-root", root}
		if verb == "extract" {
			args = append(args, ".github/workflows/check.yaml")
		}
		out, stderr, code := runCmd(t, args...)
		if code != 0 || stderr != "" {
			t.Fatalf("%s exit %d: %s%s", verb, code, stderr, out)
		}
		if verb == "facts" && strings.Contains(out, "withheld-ref-canary") {
			t.Fatalf("facts printed the ref: %s", out)
		}
		for _, want := range []string{`"gha.workflow.trigger"`, `"workflow_run"`, `"gha.checkout.persist"`, `"off"`, `"literal"`, `"unreadable-with"`} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: no %s in %s", verb, want, out)
			}
		}
	}
}

func TestFactsDeclaredVersionsOfManagedAndNativeTrees(t *testing.T) {
	root := t.TempDir()
	write(t, root, "A.cs", "class A {}\n")
	write(t, root, "A.csproj", "<Project><PropertyGroup><TargetFramework>net8.0</TargetFramework></PropertyGroup></Project>\n")
	write(t, root, "composer.json", `{"require":{"php":">=8.1"}}`)
	write(t, root, "a.gemspec", "Gem::Specification.new do |s|\n  s.required_ruby_version = \">= 3.0\"\nend\n")
	write(t, root, "CMakeLists.txt", "set(CMAKE_C_STANDARD 11)\ntarget_compile_features(a PUBLIC cxx_std_17)\n")
	wire, _, _ := runCmd(t, "facts", "-root", root)
	if err := validator(t, "facts")([]byte(wire)); err != nil {
		t.Fatalf("document does not validate: %v", err)
	}
	var report factsReport
	if err := json.Unmarshal([]byte(wire), &report); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, row := range report.DeclaredVersions {
		if row.Constraint != "" {
			got = append(got, row.Dialects[0]+" "+row.Path+" "+row.Constraint)
		}
	}
	want := []string{"c CMakeLists.txt 11", "cpp CMakeLists.txt 17", "csharp A.csproj net8.0", "php composer.json >=8.1", "ruby a.gemspec >= 3.0"}
	if !slices.Equal(got, want) {
		t.Fatalf("declared versions %q, want %q", got, want)
	}
}

func TestFactsTypeScriptReleases(t *testing.T) {
	for _, tc := range []struct{ constraint, support string }{
		{"2.7.2", "version-unmeasured"}, {"2.8.4", "proven"}, {"4.9.5", "proven"}, {"5.9.3", "proven"},
		{"6.0.0", "version-unmeasured"}, {">=5.9", "version-unmeasured"}, {"^5.2.2", "unknown"},
	} {
		root := t.TempDir()
		write(t, root, "package.json", `{"devDependencies":{"typescript":"`+tc.constraint+`"},"engines":{"node":"5.2"}}`)
		wire, stderr, code := runCmd(t, "facts", "-root", root)
		if code != 0 {
			t.Fatalf("facts exit %d: %s", code, stderr)
		}
		var report factsReport
		if err := json.Unmarshal([]byte(wire), &report); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, v := range report.DeclaredVersions {
			if v.Constraint != "" {
				if v.Key == "typescript" && !slices.Equal(v.Dialects, []string{"typescript", "javascript"}) {
					t.Fatalf("expected TypeScript as the first dialect: %+v", v)
				}
				got[v.Key] = v.Support
			}
		}
		if !reflect.DeepEqual(got, map[string]string{"typescript": tc.support, "engines.node": "unknown"}) {
			t.Errorf("%s: got %v, want TypeScript %s and no Node claim", tc.constraint, got, tc.support)
		}
	}
}

func TestFactsTypeScriptDoesNotBorrowPackageFields(t *testing.T) {
	root := t.TempDir()
	write(t, root, "tsconfig.json", `{"devDependencies":{"typescript":"5.9.3"},"compilerOptions":{"target":"ES2022"}}`)
	wire, stderr, code := runCmd(t, "facts", "-root", root)
	if code != 0 {
		t.Fatalf("facts exit %d: %s", code, stderr)
	}
	var report factsReport
	if err := json.Unmarshal([]byte(wire), &report); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range report.DeclaredVersions {
		if v.Key == "typescript" || v.Support == "proven" {
			t.Errorf("unexpected package support in tsconfig: %+v", v)
		}
		if v.Key == "target" && v.Constraint == "ES2022" && v.Support == "unknown" {
			found = true
		}
	}
	if !found {
		t.Fatal("lost the real compiler target")
	}
}

// The Python grammar trials disagree for formatted strings. Even the
// adjacent release must not inherit the result for async/await.
func TestFactsEarlierCohorts(t *testing.T) {
	for _, tc := range []struct{ goVersion, python, goSupport, pySupport string }{
		{"1.24", "3.5", "proven", "proven"},
		{"1.25", "3.4", "proven", "version-unmeasured"},
		{"1.27", "3.6", "version-unmeasured", "version-unmeasured"},
		{"1.23", "3.7", "proven", "version-unmeasured"},
	} {
		t.Run(tc.goVersion+"-"+tc.python, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "go.mod", "module x\n\ngo "+tc.goVersion+"\n")
			write(t, root, ".python-version", tc.python+"\n")
			wire, stderr, code := runCmd(t, "facts", "-root", root)
			if code != 0 {
				t.Fatalf("facts exit %d: %s", code, stderr)
			}
			var report factsReport
			if err := json.Unmarshal([]byte(wire), &report); err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, v := range report.DeclaredVersions {
				if v.Constraint != "" {
					if _, dup := got[v.Path]; dup {
						t.Fatalf("duplicate declaration for %s", v.Path)
					}
					got[v.Path] = v.Constraint + " " + v.Support
				}
			}
			want := map[string]string{"go.mod": tc.goVersion + " " + tc.goSupport, ".python-version": tc.python + " " + tc.pySupport}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("support %v, want %v", got, want)
			}
		})
	}
}
