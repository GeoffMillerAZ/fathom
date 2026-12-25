package lang_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type ghaOracleSite struct {
	Line  int
	Value string
}

type ghaOraclePermissions struct {
	Line   int
	Grants any
}

type ghaOracleDeclared struct {
	Name       string
	Line       int
	Required   bool
	Type       string
	HasDefault bool `json:"has_default"`
}

type ghaOracleFile struct {
	Permissions *ghaOraclePermissions
	Declaration *struct {
		Inputs, Secrets []ghaOracleDeclared
		Outputs         []string
	}
	Uses []ghaOracleSite
	Jobs []struct {
		ID          string
		Permissions *ghaOraclePermissions
		Uses        []ghaOracleSite
		Images      []ghaOracleSite
		MatrixLine  int `json:"matrix_line"`
		Contract    *struct {
			Inputs, Secrets []string
			Inherited       bool
		}
	}
}

func TestLX26PinnedActionsFacts(t *testing.T) {
	tree := os.DirFS(filepath.Join("..", "..", "internal", "extractor", "dialects", "github-actions", "testdata", "lx-26"))
	raw, err := fs.ReadFile(tree, "oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle map[string]ghaOracleFile
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	reader := newReader(t)
	paths := make([]string, 0, len(oracle))
	for p := range oracle {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	files := make([]view.FileResult, 0, len(paths))
	for _, file := range paths {
		oracleFile := oracle[file]
		t.Run(file, func(t *testing.T) {
			source, err := fs.ReadFile(tree, file)
			if err != nil {
				t.Fatal(err)
			}
			got, err := reader.Extract(context.Background(), lang.File{Path: file, Src: source, Siblings: paths})
			if err != nil || got.Incomplete || got.Dialect != "github-actions" {
				t.Fatalf("read: %+v (%v)", got, err)
			}
			files = append(files, view.FileResult{Path: file, Result: got})
			root := ghaSymbol(t, got, "", "GHAWorkflow", "GHAActionDef")
			assertGHAPermissions(t, got, root, "gha.workflow.permissions", oracleFile.Permissions)
			assertGHAUses(t, got, root, oracleFile.Uses)
			if declaration := oracleFile.Declaration; declaration != nil {
				for _, input := range declaration.Inputs {
					prefix := "gha.workflow_call.input." + input.Name
					assertGHAFact(t, got, root, prefix+".present", "declared", input.Line)
					assertGHAFact(t, got, root, prefix+".type", input.Type, 0)
					assertGHABool(t, got, root, prefix+".required", input.Required)
					assertGHABool(t, got, root, prefix+".default", input.HasDefault)
				}
				for _, secret := range declaration.Secrets {
					prefix := "gha.workflow_call.secret." + secret.Name
					assertGHAFact(t, got, root, prefix+".present", "declared", secret.Line)
					assertGHABool(t, got, root, prefix+".required", secret.Required)
				}
				for _, output := range declaration.Outputs {
					assertGHAFact(t, got, root, "gha.workflow_call.output."+output+".present", "declared", 0)
				}
			}
			for _, job := range oracleFile.Jobs {
				key := ghaSymbol(t, got, job.ID, "GHAJob")
				assertGHAPermissions(t, got, key, "gha.job.permissions", job.Permissions)
				assertGHAUses(t, got, key, job.Uses)
				if job.MatrixLine != 0 && !slices.ContainsFunc(got.Unresolved, func(u lang.Unresolved) bool {
					return u.From == key && u.Edge == "gha.matrix" && u.Reason == "matrix-instances" && u.Line == job.MatrixLine
				}) {
					t.Errorf("job %s lacks matrix line %d", job.ID, job.MatrixLine)
				}
				for _, image := range job.Images {
					if !slices.ContainsFunc(got.References, func(ref lang.Reference) bool {
						return ref.From == key && ref.To == image.Value && ref.Line == image.Line
					}) {
						t.Errorf("job %s lacks image reference %s at %d", job.ID, image.Value, image.Line)
					}
					assertGHAImage(t, got, key, image)
				}
				if contract := job.Contract; contract != nil {
					for _, name := range contract.Inputs {
						assertGHABool(t, got, key, "gha.with."+name+".class", true)
					}
					for _, name := range contract.Secrets {
						assertGHAFact(t, got, key, "gha.secret."+name+".present", "supplied", 0)
					}
					assertGHABool(t, got, key, "gha.secrets.mode", contract.Inherited)
				}
			}
			serialized, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			for _, value := range []string{"BUILD_CREDENTIAL", "wrong-type", "unexpected"} {
				if strings.Contains(string(serialized), value) {
					t.Errorf("report exposed caller value %q", value)
				}
			}
		})
	}

	var workflowLinks, remoteActions, localActions int
	for _, link := range view.Links(files) {
		if link.Family != "github-actions" {
			continue
		}
		if link.Edge == "uses_action" {
			if link.To != nil && link.To.Path == ".github/actions/helper/action.yml" && link.Status == "linked" && len(link.Checks) == 0 {
				localActions++
				continue
			}
			remoteActions++
			if link.Status != "unknown" || link.Reason != "remote" || link.To != nil || len(link.Checks) != 0 {
				t.Errorf("unexpected remote action: %+v", link)
			}
			continue
		}
		if link.Edge != "calls_workflow" {
			t.Errorf("unexpected Actions edge: %+v", link)
			continue
		}
		workflowLinks++
		var expected []view.LinkCheck
		wantReason := ""
		switch filepath.Base(link.From.Path) + ":" + strconv.Itoa(link.Line) {
		case "caller.yml:8":
			expected = []view.LinkCheck{
				{Subject: "input", Name: "attempts", Outcome: "matched"},
				{Subject: "input", Name: "label", Outcome: "matched"},
				{Subject: "input", Name: "publish", Outcome: "defaulted"},
				{Subject: "secret", Name: "credential", Outcome: "matched"},
			}
		case "caller.yml:15":
			expected = []view.LinkCheck{
				{Subject: "input", Name: "attempts", Outcome: "defaulted"},
				{Subject: "input", Name: "label", Outcome: "matched"},
				{Subject: "input", Name: "publish", Outcome: "defaulted"},
				{Subject: "secret", Name: "credential", Outcome: "unknown"},
				{Subject: "secret", Name: "optional", Outcome: "unknown"},
			}
		case "caller.yml:20":
			wantReason = "remote"
		case "refusals.yml:5":
			wantReason = "target-not-in-tree"
		case "refusals.yml:7":
			expected = []view.LinkCheck{
				{Subject: "input", Name: "attempts", Outcome: "matched"},
				{Subject: "input", Name: "extra", Outcome: "undeclared"},
				{Subject: "input", Name: "label", Outcome: "missing-required"},
				{Subject: "input", Name: "publish", Outcome: "defaulted"},
				{Subject: "secret", Name: "credential", Outcome: "missing-required"},
				{Subject: "secret", Name: "extra", Outcome: "undeclared"},
			}
		default:
			t.Errorf("unexpected contract link: %+v", link)
		}
		if wantReason != "" {
			wantStatus := "unknown"
			if wantReason == "target-not-in-tree" {
				wantStatus = "missing"
			}
			if link.Status != wantStatus || link.Reason != wantReason || link.To != nil || len(link.Checks) != 0 {
				t.Errorf("unexpected refusal: %+v, want %s", link, wantReason)
			}
		} else if link.Status != "linked" || link.To == nil || !reflect.DeepEqual(link.Checks, expected) {
			t.Errorf("unexpected contract: %+v, want %+v", link, expected)
		}
	}
	if workflowLinks != 5 || remoteActions != 7 || localActions != 1 {
		t.Errorf("links: %d workflow contracts, %d remote actions, %d local actions, want 5, 7, 1", workflowLinks, remoteActions, localActions)
	}
}

func ghaSymbol(t *testing.T, result lang.Result, name string, kinds ...string) string {
	t.Helper()
	for _, symbol := range result.Symbols {
		if (name == "" || symbol.Name == name) && slices.Contains(kinds, symbol.Kind) {
			return symbol.Key
		}
	}
	t.Fatalf("missing %v symbol %q", kinds, name)
	return ""
}

func assertGHAPermissions(t *testing.T, result lang.Result, owner, key string, want *ghaOraclePermissions) {
	t.Helper()
	if want == nil {
		assertGHABool(t, result, owner, key, false)
		return
	}
	switch grants := want.Grants.(type) {
	case string:
		assertGHAFact(t, result, owner, key, grants, want.Line)
	case map[string]any:
		assertGHAFact(t, result, owner, key, "map", want.Line)
		for scope, grant := range grants {
			assertGHAFact(t, result, owner, key+"."+scope+".grant", grant.(string), 0)
		}
	default:
		t.Errorf("invalid oracle permission %v", want.Grants)
	}
}

func assertGHAUses(t *testing.T, result lang.Result, owner string, uses []ghaOracleSite) {
	t.Helper()
	got := 0
	for _, fact := range result.Facts {
		if fact.Entity == owner && fact.Key == "gha.uses.pin_class" {
			got++
		}
	}
	if got != len(uses) {
		t.Errorf("%s pin sites: got %d, parser reported %d", owner, got, len(uses))
	}
	for _, use := range uses {
		pin := "unknown"
		switch {
		case strings.HasPrefix(use.Value, "./"):
			pin = "local"
		case strings.HasPrefix(use.Value, "docker://"):
			pin = "container"
		case strings.Contains(use.Value, "@refs/tags/"):
			pin = "tag"
		case strings.Contains(use.Value, "@refs/heads/"):
			pin = "branch"
		case strings.Contains(use.Value, "@aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"):
			pin = "commit"
		}
		assertGHAFact(t, result, owner, "gha.uses.pin_class", pin, use.Line)
		if pin == "container" {
			assertGHAImage(t, result, owner, ghaOracleSite{Line: use.Line, Value: strings.TrimPrefix(use.Value, "docker://")})
		}
	}
}

func assertGHAImage(t *testing.T, result lang.Result, owner string, site ghaOracleSite) {
	t.Helper()
	registry, tag, digest, pin := "", "", "", "untagged"
	var repository string
	const hash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	switch site.Value {
	case "example/cache":
		repository = "example/cache"
	case "example/image:1":
		repository, tag, pin = "example/image", "1", "tag"
	case "example/image@" + hash:
		repository, digest, pin = "example/image", hash, "digest"
	case "registry.example.test:5000/team/builder:2.0@" + hash:
		registry, repository, tag, digest, pin = "registry.example.test:5000", "team/builder", "2.0", hash, "digest"
	default:
		t.Fatalf("add expected image parts for %q", site.Value)
	}
	for key, value := range map[string]string{
		"registry": registry, "repository": repository, "tag": tag, "digest": digest,
		"pin_class": pin, "value_class": "literal",
	} {
		assertGHAFact(t, result, owner, "image."+key, value, site.Line)
	}
}

func assertGHABool(t *testing.T, result lang.Result, owner, key string, want bool) {
	t.Helper()
	got := slices.ContainsFunc(result.Facts, func(fact lang.Fact) bool { return fact.Entity == owner && fact.Key == key })
	if got != want {
		t.Errorf("%s on %s present %v, want %v", key, owner, got, want)
	}
}

func assertGHAFact(t *testing.T, result lang.Result, owner, key, value string, line int) {
	t.Helper()
	if !slices.ContainsFunc(result.Facts, func(fact lang.Fact) bool {
		return fact.Entity == owner && fact.Key == key && fact.Value == value && (line == 0 || fact.Line == line)
	}) {
		t.Errorf("no %s=%s on %s at line %d", key, value, owner, line)
	}
}

func TestLX26DeclarationAndReferenceRefusals(t *testing.T) {
	const caller = ".github/workflows/ci.yml"
	const workflow = ".github/workflows/callee.yml"
	const imageAction = ".github/actions/image/action.yml"
	const badAction = ".github/actions/invalid/action.yml"
	const localBuild = ".github/actions/local/action.yml"
	input := map[string]string{
		caller: `name: Caller
on: push
jobs:
  false-call:
    uses: ./.github/workflows/false.yml
  sequence-inputs:
    uses: ./.github/workflows/sequence-inputs.yml
  exact:
    uses: ./.github/workflows/callee.yml
    with:
      DOTTED.INPUT: literal
  scalar:
    uses: ./.github/workflows/scalar.yml
  sequence:
    uses: ./.github/workflows/sequence.yml
  malformed-remote:
    uses: example/repo@0123456789abcdef0123456789abcdef01234567
  steps:
    runs-on: linux
    steps:
      - uses: nonsense
      - uses: .\.github\actions\image
      - uses: ./.github/actions/image
      - uses: ./.github/actions/invalid
      - uses: [bad]
      - uses: ./.github/actions/composite
  list-default:
    uses: ./.github/workflows/list-default.yml
`,
		workflow: `name: Callee
on:
  workflow_call:
    inputs:
      dotted.input:
        type: string
jobs:
  verify:
    runs-on: linux
    steps:
      - run: echo valid
`,
		".github/workflows/false.yml":           "name: Invalid\non: {workflow_call: false}\njobs: {}\n",
		".github/workflows/sequence-inputs.yml": "name: Invalid\non: {workflow_call: {inputs: [label]}}\njobs: {}\n",
		".github/workflows/scalar.yml":          "name: Scalar\non: workflow_call\njobs: {}\n",
		".github/workflows/sequence.yml":        "name: Sequence\non: [workflow_call]\njobs: {}\n",
		imageAction:                             "name: Image\ndescription: Example\nruns: {using: docker, image: 'docker://alpine:3.19'}\n",
		badAction:                               "name: Invalid\ndescription: Example\nruns: {}\n",
		localBuild:                              "name: Local build\ndescription: Example\nruns: {using: docker, image: Dockerfile}\n",
		".github/actions/composite/action.yml":  "name: Invalid\ndescription: Example\nruns: {using: composite, steps: [42]}\n",
		".github/workflows/list-default.yml":    "name: Invalid\non: {workflow_call: {inputs: {label: {type: string, default: [one]}}}}\njobs: {}\n",
	}
	var siblings []string
	for name := range input {
		siblings = append(siblings, name)
	}
	slices.Sort(siblings)
	reader := newReader(t)
	parsed := make([]view.FileResult, 0, len(input))
	for _, path := range siblings {
		got, err := reader.Extract(context.Background(), lang.File{Path: path, Src: []byte(input[path]), Siblings: siblings})
		if err != nil || got.Dialect != "github-actions" {
			t.Fatalf("%s: %s %v", path, got.Dialect, err)
		}
		parsed = append(parsed, view.FileResult{Path: path, Result: got})
		if path == caller {
			for _, f := range got.Facts {
				if f.Key == "gha.uses.pin_class" && f.Line == 17 && f.Value != "unknown" {
					t.Errorf("malformed reusable source has pin %+v", f)
				}
			}
		}
		if path == localBuild && (got.Incomplete || slices.ContainsFunc(got.Facts, func(f lang.Fact) bool {
			return strings.HasPrefix(f.Key, "image.")
		})) {
			t.Errorf("local Dockerfile reported as an external image: %+v", got)
		}
		if path == imageAction {
			if !slices.ContainsFunc(got.References, func(r lang.Reference) bool {
				return r.Edge == "runs" && r.To == "docker://alpine:3.19" && r.Line == 3
			}) {
				t.Errorf("external image loses its written reference: %+v", got.References)
			}
			owner := ghaSymbol(t, got, "", "GHAActionDef")
			for key, value := range map[string]string{"image.registry": "", "image.repository": "alpine", "image.tag": "3.19", "image.digest": "", "image.pin_class": "tag", "image.value_class": "literal"} {
				assertGHAFact(t, got, owner, key, value, 3)
			}
		}
	}
	want := map[int]string{5: "unreadable", 7: "unreadable", 9: "linked", 13: "linked", 15: "linked", 17: "unreadable", 21: "unreadable", 22: "unreadable", 23: "linked", 24: "unreadable", 25: "unreadable", 26: "unreadable", 28: "unreadable"}
	for _, link := range view.Links(parsed) {
		if link.From.Path != caller {
			t.Errorf("unexpected link %+v", link)
			continue
		}
		status := link.Reason
		if link.To != nil {
			status = link.Status
		}
		if status != want[link.Line] || (link.To == nil && len(link.Checks) != 0) {
			t.Errorf("line %d: link %+v, want %s", link.Line, link, want[link.Line])
		}
		if link.Line == 25 && (link.Edge != "uses_action" || link.From.Key != "ci.steps") {
			t.Errorf("malformed uses site loses its owner or edge: %+v", link)
		}
		if link.Line == 9 && !reflect.DeepEqual(link.Checks, []view.LinkCheck{{Subject: "input", Name: "dotted.input", Outcome: "matched"}}) {
			t.Errorf("dotted input check: %+v", link.Checks)
		}
		delete(want, link.Line)
	}
	if len(want) != 0 {
		t.Errorf("missing links: %v", want)
	}
}

func TestLX26InvalidActionsRetainWrittenUseSites(t *testing.T) {
	const caller = ".github/workflows/ci.yml"
	const inputs = ".github/actions/inputs/action.yml"
	const invalid = ".github/actions/invalid/action.yml"
	files := map[string]string{
		caller: `on: push
jobs:
  steps:
    runs-on: linux
    steps:
      - uses: ./.github/actions/inputs
      - uses: ./.github/actions/invalid
      - uses:
          invalid-name
      - uses: example/tool@v2
`,
		inputs:  "name: Inputs\ndescription: Scope\nruns: {using: composite, steps: [{uses: example/tool@v1, with: [bad]}]}\n",
		invalid: "name: Invalid\ndescription: Scope\nruns: {using: composite, steps: [{uses: [bad]}]}\n",
	}
	var siblings []string
	for file := range files {
		siblings = append(siblings, file)
	}
	slices.Sort(siblings)
	reader := newReader(t)
	var parsed []view.FileResult
	for _, file := range siblings {
		result, err := reader.Extract(context.Background(), lang.File{Path: file, Src: []byte(files[file]), Siblings: siblings})
		if err != nil || result.Dialect != "github-actions" {
			t.Fatalf("%s: %+v %v", file, result, err)
		}
		if file != caller && !result.Incomplete {
			t.Errorf("malformed action target remained readable at %s", file)
		}
		parsed = append(parsed, view.FileResult{Path: file, Result: result})
	}
	type site struct {
		path, owner string
		line        int
	}
	want := map[site]string{
		{caller, "ci.steps", 6}:        "unreadable",
		{caller, "ci.steps", 7}:        "unreadable",
		{caller, "ci.steps", 9}:        "unreadable",
		{caller, "ci.steps", 10}:       "remote",
		{inputs, "action.Inputs", 3}:   "unreadable",
		{invalid, "action.Invalid", 3}: "unreadable",
	}
	for _, link := range view.Links(parsed) {
		key := site{link.From.Path, link.From.Key, link.Line}
		if link.Edge != "uses_action" || link.Status != "unknown" || link.To != nil ||
			len(link.Checks) != 0 || want[key] != link.Reason {
			t.Errorf("unexpected occurrence %+v", link)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Errorf("missing occurrences %+v", want)
	}
}

func TestLX26CompositeStepExpressionsAndUniqueSourcePaths(t *testing.T) {
	const caller = ".github/workflows/ci.yml"
	const header = "name: Action\ndescription: Example\nruns:\n  using: composite\n  steps:\n"
	const use = "    - uses: example/tool@v1\n"
	reader := newReader(t)
	for _, tc := range []struct {
		name     string
		source   string
		usable   bool
		siteLine int
	}{
		{"trailing-dot", header + use + "      with: '${{ inputs. }}'\n", false, 6},
		{"empty-with", header + use + "      with: '${{ }}'\n", false, 6},
		{"empty-env", header + use + "      env: '${{ }}'\n", false, 6},
		{"empty-continue", header + use + "      continue-on-error: '${{ }}'\n", false, 6},
		{"embedded-malformed", header + use + "      env: {ARG: 'prefix ${{ inputs. }}'}\n", false, 6},
		{"access", header + use + "      with: '${{ inputs.arguments }}'\n", true, 6},
		{"group", header + use + "      continue-on-error: '${{ (inputs.flag == ''true'') || contains(inputs.labels, ''test'') }}'\n", true, 6},
		{"quoted-delimiter", header + use + "      env: {ARG: 'start ${{ format(''x}}y'', inputs.arg) }} end'}\n", true, 6},
		{"malformed-env-key", header + use + "      env: {'${{ inputs. }}': x}\n", false, 6},
		{"malformed-with-key", header + use + "      with: {'${{ inputs. }}': x}\n", false, 6},
		{"expression-env-key", header + use + "      env: {'${{ inputs.label }}': x}\n", true, 6},
		{"expression-with-key", header + use + "      with: {'${{ inputs.label }}': x}\n", true, 6},
		{"literal-env-key", header + use + "      env: {ARG: x}\n", true, 6},
		{"literal-with-key", header + use + "      with: {ARG: x}\n", true, 6},
		{"duplicate-description", "name: Action\ndescription: First\ndescription: Second\nruns:\n  using: composite\n  steps:\n    - uses: [bad]\n", false, 7},
		{"duplicate-owner", "name: First\nname: Second\ndescription: Example\nruns:\n  using: composite\n  steps:\n" + use, false, 0},
		{"duplicate-steps", header + use + "  steps:\n    - uses: example/other@v2\n", false, 0},
		{"duplicate-uses", header + use + "      uses: example/other@v2\n", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const target = ".github/actions/target/action.yml"
			workflow := "on: push\njobs:\n  test:\n    runs-on: linux\n    steps:\n      - uses: ./.github/actions/target\n"
			var results []view.FileResult
			for _, file := range []lang.File{
				{Path: caller, Src: []byte(workflow), Siblings: []string{caller, target}},
				{Path: target, Src: []byte(tc.source), Siblings: []string{caller, target}},
			} {
				got, err := reader.Extract(context.Background(), file)
				if err != nil || got.Dialect != "github-actions" {
					t.Fatalf("read %s: %+v (%v)", file.Path, got, err)
				}
				if file.Path == target && got.Incomplete == tc.usable {
					t.Errorf("action completeness: got %t, want %t", !got.Incomplete, tc.usable)
				}
				results = append(results, view.FileResult{Path: file.Path, Result: got})
			}
			var childSites, calls int
			for _, link := range view.Links(results) {
				if link.Edge != "uses_action" || len(link.Checks) != 0 {
					t.Errorf("unexpected link %+v", link)
				}
				if link.From.Path == caller {
					calls++
					if tc.usable {
						end := view.LinkEnd{Path: target, Key: "action.Action"}
						if link.Status != "linked" || link.To == nil || *link.To != end {
							t.Errorf("valid target: %+v", link)
						}
					} else if link.Status != "unknown" || link.To != nil || link.Reason != "unreadable" {
						t.Errorf("invalid target: %+v", link)
					}
				} else {
					childSites++
					reason := "unreadable"
					if tc.usable {
						reason = "remote"
					}
					if link.From != (view.LinkEnd{Path: target, Key: "action.Action"}) ||
						link.Line != tc.siteLine || link.Status != "unknown" || link.To != nil || link.Reason != reason {
						t.Errorf("written child site: %+v", link)
					}
				}
			}
			wantChildren := 0
			if tc.siteLine != 0 {
				wantChildren = 1
			}
			if calls != 1 || childSites != wantChildren {
				t.Errorf("got %d calls and %d children, want 1 and %d", calls, childSites, wantChildren)
			}
		})
	}
}
