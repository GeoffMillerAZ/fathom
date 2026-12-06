package view

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// LX-55b fixtures, written from scratch. Each tree is read by the default
// Reader and joined by Links; every operand of every Compose and GitHub
// Actions link is rendered as role=bytes (the bytes at its range) or
// role!reason (withheld), in link order.

func lx55bRead(t *testing.T, rd *lang.Reader, tree map[string]string) []FileResult {
	t.Helper()
	names := make([]string, 0, len(tree))
	for name := range tree {
		names = append(names, name)
	}
	sort.Strings(names)
	var files []FileResult
	for _, name := range names {
		res, err := rd.Extract(context.Background(), lang.File{Path: name, Src: []byte(tree[name]), Siblings: names})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		files = append(files, FileResult{Path: name, Result: res})
	}
	return files
}

func lx55bReader(t *testing.T) *lang.Reader {
	t.Helper()
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rd.Close() })
	return rd
}

// lx55bRender renders the operands of every link from the given file.
func lx55bRender(t *testing.T, tree map[string]string, links []Link, from string) []string {
	t.Helper()
	var out []string
	for _, link := range links {
		if link.From.Path != from {
			continue
		}
		for _, op := range link.Operands {
			if (op.Range == nil) == (op.Withheld == "") {
				t.Fatalf("operand %+v: exactly one of range and withheld must be set", op)
			}
			if op.Range != nil {
				src := tree[from]
				if op.Range.StartByte < 0 || op.Range.EndByte > len(src) || op.Range.StartByte > op.Range.EndByte {
					t.Fatalf("operand %+v outside %d bytes", op, len(src))
				}
				out = append(out, op.Role+"="+src[op.Range.StartByte:op.Range.EndByte])
			} else {
				out = append(out, op.Role+"!"+op.Withheld)
			}
		}
	}
	return out
}

type lx55bFixture struct {
	name  string
	file  string // the file the links start from
	src   string
	extra map[string]string
	want  []string
}

func (f lx55bFixture) tree() map[string]string {
	tree := map[string]string{f.file: f.src}
	for k, v := range f.extra {
		tree[k] = v
	}
	return tree
}

const lx55bAction = "name: a\ndescription: d\nruns:\n  using: composite\n  steps:\n    - run: echo\n      shell: bash\n"

func wf(body string) string { return "on: push\njobs:\n" + body }

// lx55bFixtures holds at least five fixtures per quoted form and per
// withheld reason the reader can reach, and the C4 controls. Those marked
// "shape" take a real file's shape, written from scratch.
var lx55bFixtures = []lx55bFixture{
	// single quoted
	{name: "single-context", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: './app'\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "single-doubled", file: "compose.yaml", src: "services:\n  web:\n    build: './it''s'\n", want: []string{"context=./it''s", "dockerfile!not-written"}},
	{name: "single-include", file: "compose.yaml", src: "include:\n  - './base.yaml'\n", want: []string{"path=./base.yaml"}},
	{name: "single-extends", file: "compose.yaml", src: "services:\n  web:\n    extends:\n      file: 'common.yaml'\n      service: base\n", want: []string{"path=common.yaml"}},
	{name: "single-dockerfile-crlf", file: "compose.yaml", src: "services:\r\n  web:\r\n    build:\r\n      context: ./app\r\n      dockerfile: 'Docker file'\r\n", want: []string{"context=./app", "dockerfile=Docker file"}},
	{name: "single-uses-shape", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n      - name: Set up\n        uses: './.github/actions/setup'\n        with:\n          cache: true\n"), want: []string{"path=./.github/actions/setup"}},
	{name: "single-shape", file: "docker-compose.yml", src: "services:\n  api:\n    build:\n      context: '.'\n      dockerfile: 'docker/api.Dockerfile'\n    ports:\n      - \"8080:8080\"\n    depends_on:\n      - db\n  db:\n    image: postgres:16\n", want: []string{"context=.", "dockerfile=docker/api.Dockerfile"}},
	// double quoted
	{name: "double-context", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: \"./app\"\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "double-include-flow", file: "compose.yaml", src: "include: [\"./a.yaml\", \"./b.yaml\"]\n", want: []string{"path=./a.yaml", "path=./b.yaml"}},
	{name: "double-extends", file: "compose.yaml", src: "services:\n  web:\n    extends: {file: \"common.yaml\", service: base}\n", want: []string{"path=common.yaml"}},
	{name: "double-non-ascii", file: "compose.yaml", src: "services:\n  web:\n    build: {context: \"./é\", dockerfile: ./ü/Dockerfile}\n", want: []string{"context=./é", "dockerfile=./ü/Dockerfile"}},
	{name: "double-uses-workflow", file: ".github/workflows/ci.yml", src: wf("  call:\n    uses: \"./.github/workflows/reuse.yml\"\n"), want: []string{"path=./.github/workflows/reuse.yml"}},
	{name: "double-shape", file: "compose.yaml", src: "services:\n  frontend:\n    build:\n      context: \"./frontend\"\n      dockerfile: \"Dockerfile.prod\"\n      args:\n        NODE_ENV: production\n", want: []string{"context=./frontend", "dockerfile=Dockerfile.prod"}},
	// block-scalar
	{name: "block-literal", file: "compose.yaml", src: "services:\n  web:\n    build: |\n      ./app\n", want: []string{"context!block-scalar", "dockerfile!not-written"}},
	{name: "block-folded", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: >-\n        ./app\n", want: []string{"context!block-scalar", "dockerfile!not-written"}},
	{name: "block-dockerfile", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: .\n      dockerfile: |-\n        Dockerfile\n", want: []string{"context=.", "dockerfile!block-scalar"}},
	{name: "block-include", file: "compose.yaml", src: "include:\n  - >-\n    ./base.yaml\n", want: []string{"path!block-scalar"}},
	{name: "block-extends", file: "compose.yaml", src: "services:\n  web:\n    extends:\n      file: |-\n        common.yaml\n      service: base\n", want: []string{"path!block-scalar"}},
	{name: "block-uses-shape", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: >-\n          ./.github/actions/setup\n"), want: []string{"path!block-scalar"}},
	// multi-line
	{name: "multi-plain", file: "compose.yaml", src: "services:\n  web:\n    build: ./a\n      b\n", want: []string{"context!multi-line", "dockerfile!not-written"}},
	{name: "multi-single", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: './a\n        b'\n", want: []string{"context!multi-line", "dockerfile!not-written"}},
	{name: "multi-double", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: .\n      dockerfile: \"Docker\n        file\"\n", want: []string{"context=.", "dockerfile!multi-line"}},
	{name: "multi-include", file: "compose.yaml", src: "include:\n  - ./a\n    b.yaml\n", want: []string{"path!multi-line"}},
	{name: "multi-extends", file: "compose.yaml", src: "services:\n  web:\n    extends:\n      file: common\n        .yaml\n      service: base\n", want: []string{"path!multi-line"}},
	{name: "multi-uses-shape", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: ./.github/actions/\n          setup\n"), want: []string{"path!multi-line"}},
	// escape
	{name: "escape-tab", file: "compose.yaml", src: "services:\n  web:\n    build: \"./a\\tb\"\n", want: []string{"context!escape", "dockerfile!not-written"}},
	{name: "escape-backslash", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: \"./a\\\\b\"\n", want: []string{"context!escape", "dockerfile!not-written"}},
	{name: "escape-quote", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: .\n      dockerfile: \"Docker\\\"file\"\n", want: []string{"context=.", "dockerfile!escape"}},
	{name: "escape-include", file: "compose.yaml", src: "include:\n  - \"./b\\u00e9.yaml\"\n", want: []string{"path!escape"}},
	{name: "escape-extends", file: "compose.yaml", src: "services:\n  web:\n    extends:\n      file: \"common\\x2eyaml\"\n      service: base\n", want: []string{"path!escape"}},
	{name: "escape-uses-shape", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: \"./.github/actions/set\\u0075p\"\n"), want: []string{"path!escape"}},
	// alias
	{name: "alias-context", file: "compose.yaml", src: "x-ctx: &ctx ./app\nservices:\n  web:\n    build:\n      context: *ctx\n", want: []string{"context!alias", "dockerfile!not-written"}},
	{name: "alias-build", file: "compose.yaml", src: "x-ctx: &ctx ./app\nservices:\n  web:\n    build: *ctx\n", want: []string{"context!alias", "dockerfile!not-written"}},
	{name: "alias-dockerfile", file: "compose.yaml", src: "x-df: &df Dockerfile.dev\nservices:\n  web:\n    build:\n      context: .\n      dockerfile: *df\n", want: []string{"context=.", "dockerfile!alias"}},
	{name: "alias-include", file: "compose.yaml", src: "x-base: &base ./base.yaml\ninclude:\n  - *base\n", want: []string{"path!alias"}},
	{name: "alias-extends-shape", file: "compose.yaml", src: "x-common: &common common.yaml\nservices:\n  web:\n    extends:\n      file: *common\n      service: base\n  worker:\n    extends:\n      file: *common\n      service: base\n", want: []string{"path!alias", "path!alias"}},
	// property
	{name: "property-anchor", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: &ctx ./app\n", want: []string{"context!property", "dockerfile!not-written"}},
	{name: "property-tag", file: "compose.yaml", src: "services:\n  web:\n    build: !!str ./app\n", want: []string{"context!property", "dockerfile!not-written"}},
	{name: "property-dockerfile", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: .\n      dockerfile: &df Dockerfile\n", want: []string{"context=.", "dockerfile!property"}},
	{name: "property-include", file: "compose.yaml", src: "include:\n  - !!str ./base.yaml\n", want: []string{"path!property"}},
	{name: "property-extends-shape", file: "compose.yaml", src: "services:\n  web:\n    extends:\n      file: &common common.yaml\n      service: base\n  worker:\n    extends:\n      file: *common\n      service: base\n", want: []string{"path!property", "path!alias"}},
	// merge
	{name: "merge-both", file: "compose.yaml", src: "x-b: &b\n  context: ./app\nservices:\n  web:\n    build:\n      <<: *b\n", want: []string{"context!merge"}},
	{name: "merge-dockerfile", file: "compose.yaml", src: "x-b: &b\n  dockerfile: D\nservices:\n  web:\n    build:\n      <<: *b\n      context: ./app\n", want: []string{"context=./app", "dockerfile!merge"}},
	{name: "merge-context", file: "compose.yaml", src: "x-b: &b\n  context: ./app\nservices:\n  web:\n    build:\n      <<: *b\n      dockerfile: Dockerfile.dev\n", want: []string{"context!merge", "dockerfile=Dockerfile.dev"}},
	{name: "merge-extends", file: "compose.yaml", src: "x-e: &e\n  file: common.yaml\nservices:\n  web:\n    extends:\n      <<: *e\n      service: base\n", want: []string{"path!merge"}},
	{name: "merge-shape", file: "compose.yaml", src: "x-build: &build\n  context: ./services\n  args:\n    GO_VERSION: \"1.23\"\nservices:\n  api:\n    build:\n      <<: *build\n      dockerfile: api.Dockerfile\n  worker:\n    build:\n      <<: *build\n", want: []string{"context!merge", "dockerfile=api.Dockerfile", "context!merge"}},
	// interpolation
	{name: "interp-build", file: "compose.yaml", src: "services:\n  web:\n    build: ${CTX}\n", want: []string{"context!interpolation", "dockerfile!not-written"}},
	{name: "interp-dockerfile", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: .\n      dockerfile: $DOCKERFILE\n", want: []string{"context=.", "dockerfile!interpolation"}},
	{name: "interp-include", file: "compose.yaml", src: "include:\n  - ${BASE}/compose.yaml\n", want: []string{"path!interpolation"}},
	{name: "interp-extends", file: "compose.yaml", src: "services:\n  web:\n    extends:\n      file: ${COMMON:-common.yaml}\n      service: base\n", want: []string{"path!interpolation"}},
	{name: "interp-uses-shape", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: ${{ matrix.action }}\n"), want: []string{"path!interpolation"}},
	{name: "interp-gha-dollar-slash", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: $/act\n"), want: []string{"path=$/act"}},
	// not-written
	{name: "nw-string-build", file: "compose.yaml", src: "services:\n  web:\n    build: .\n", want: []string{"context=.", "dockerfile!not-written"}},
	{name: "nw-no-dockerfile", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: ./app\n      args: {A: b}\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "nw-no-context", file: "compose.yaml", src: "services:\n  web:\n    build:\n      dockerfile: Dockerfile.dev\n", want: []string{"context!not-written", "dockerfile=Dockerfile.dev"}},
	{name: "nw-neither", file: "compose.yaml", src: "services:\n  web:\n    build:\n      target: dev\n", want: []string{"context!not-written", "dockerfile!not-written"}},
	{name: "nw-override-shape", file: "compose.override.yaml", src: "services:\n  web:\n    build:\n      target: dev\n      args:\n        DEBUG: \"1\"\n", extra: map[string]string{"compose.yaml": "services:\n  web:\n    build: ./app\n"}},
	// no entry: extends with no file, and a remote context
	{name: "none-extends-same-file", file: "compose.yaml", src: "services:\n  base:\n    image: x\n  web:\n    extends:\n      service: base\n", want: nil},
	{name: "none-remote-context", file: "compose.yaml", src: "services:\n  web:\n    build: https://example.invalid/repo.git#main\n", want: nil},
	{name: "none-remote-uses", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n"), want: nil},
	// Round 3 binding controls.
	{name: "r3-merge-extends-no-file", file: "compose.yaml", src: "x-e: &e\n  service: base\nservices:\n  base:\n    image: x\n  web:\n    extends:\n      <<: *e\n      service: base\n"},
	{name: "r3-merge-sequence-nested", file: "compose.yaml", src: "x-c: &c {context: ./app}\nx-d: &d {dockerfile: Dockerfile.dev}\nx-b: &b {<<: *d}\nservices:\n  web:\n    build:\n      <<: [*c, *b]\n", want: []string{"context!merge", "dockerfile!merge"}},
	{name: "r3-extends-defaults", file: "compose.yaml", src: "services:\n  base:\n    build: ./app\n  web:\n    extends:\n      service: base\n    build:\n      target: dev\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "r3-alias-build-map", file: "compose.yaml", src: "x-b: &b {context: ./app, dockerfile: Dockerfile.dev}\nservices:\n  web:\n    build: *b\n", want: []string{"context!alias", "dockerfile!alias"}},
	{name: "r3-alias-service-map", file: "compose.yaml", src: "services:\n  base: &svc\n    build: {context: ./app, dockerfile: Dockerfile.dev}\n  api: *svc\n", want: []string{"context!alias", "dockerfile!alias", "context=./app", "dockerfile=Dockerfile.dev"}},
	{name: "r3-alias-step-map", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - &step {uses: ./act}\n      - *step\n"), want: []string{"path!alias", "path=./act"}},
	{name: "r3-remote-uses-expression", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: owner/repo@${{ x }}\n")},
	// plain, whole scalar: ./dir@v1 stays whole
	{name: "plain-at-version", file: ".github/workflows/ci.yml", src: wf("  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: ./dir@v1\n"), want: []string{"path=./dir@v1"}},
	{name: "plain-action-shape", file: "act/action.yml", src: "name: act\nruns:\n  using: composite\n  steps:\n    - uses: ./.github/actions/setup\n    - run: make\n      shell: bash\n", want: []string{"path=./.github/actions/setup"}},
	// C4 controls (count phase), now through the product
	{name: "c4-bom", file: "compose.yaml", src: "\xEF\xBB\xBFservices:\n  web:\n    build: ./app\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "c4-crlf", file: "compose.yaml", src: "services:\r\n  web:\r\n    build:\r\n      context: ./app\r\n      dockerfile: 'Docker file'\r\n", want: []string{"context=./app", "dockerfile=Docker file"}},
	{name: "c4-non-ascii-before", file: "compose.yaml", src: "services:\n  web:\n    build: {context: \"./é\", dockerfile: ./ü/Dockerfile}\n", want: []string{"context=./é", "dockerfile=./ü/Dockerfile"}},
	{name: "c4-tab-before-value", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context:\t./app\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "c4-flow-sequence", file: "compose.yaml", src: "include: [./a.yaml, './b.yaml', \"./c.yaml\"]\n", want: []string{"path=./a.yaml", "path=./b.yaml", "path=./c.yaml"}},
	{name: "c4-flow-mapping", file: "compose.yaml", src: "services: {web: {build: {context: ./app, dockerfile: Dockerfile.dev}}}\n", want: []string{"context=./app", "dockerfile=Dockerfile.dev"}},
	{name: "c4-comment-after", file: "compose.yaml", src: "services:\n  web:\n    build: ./app # the context\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "c4-anchor-on-value", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: &ctx ./app\n  api:\n    build:\n      context: *ctx\n", want: []string{"context!property", "dockerfile!not-written", "context!alias", "dockerfile!not-written"}},
	{name: "c4-value-next-line", file: "compose.yaml", src: "services:\n  web:\n    build:\n      context: # ./app\n                 ./app\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "c4-lone-cr", file: "compose.yaml", src: "services:\r  web:\r    build: ./app\r", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "c4-nel", file: "compose.yaml", src: "services:\u0085  web:\u0085    build: ./app\u0085", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "c4-document-start", file: "compose.yaml", src: "---\nservices:\n  web:\n    build: ./app\n", want: []string{"context=./app", "dockerfile!not-written"}},
	{name: "c4-trailing-spaces", file: "compose.yaml", src: "services:\n  web:\n    build: ./app   \n", want: []string{"context=./app", "dockerfile!not-written"}},
}

// TestLX55bOperandFixtures holds B4: every class and control has its
// fixtures, and each operand reads as expected through the product.
//
// With FATHOM_LX55B_FIXTURES_OUT set to a directory, it also writes each
// fixture file and an operands.json of every ranged operand, for the opt-in
// second parser (calibration/oracles/yaml-scalar-range, -by-offset).
func TestLX55bOperandFixtures(t *testing.T) {
	rd := lx55bReader(t)
	classes := map[string]int{}
	out := os.Getenv("FATHOM_LX55B_FIXTURES_OUT")
	type exported struct {
		Dialect string `json:"dialect"`
		Subject string `json:"subject"`
		Path    string `json:"path"`
		Form    string `json:"form"`
		Start   int    `json:"start_byte"`
		End     int    `json:"end_byte"`
	}
	var operands []exported
	for _, f := range lx55bFixtures {
		t.Run(f.name, func(t *testing.T) {
			tree := f.tree()
			links := Links(lx55bRead(t, rd, tree))
			got := lx55bRender(t, tree, links, f.file)
			if out != "" {
				dir := filepath.Join(out, f.name)
				if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f.file)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, f.file), []byte(f.src), 0o644); err != nil {
					t.Fatal(err)
				}
				for _, link := range links {
					for _, op := range link.Operands {
						if link.From.Path != f.file || op.Range == nil {
							continue
						}
						form := "plain"
						if s := op.Range.StartByte; s > 0 && (f.src[s-1] == '\'' || f.src[s-1] == '"') {
							form = map[byte]string{'\'': "single", '"': "double"}[f.src[s-1]]
						}
						operands = append(operands, exported{Dialect: "fixture", Subject: f.name, Path: f.file,
							Form: form, Start: op.Range.StartByte, End: op.Range.EndByte})
					}
				}
			}
			if !slices.Equal(got, f.want) {
				t.Fatalf("operands %q, want %q\nlinks %s", got, f.want, lx55bJSON(links))
			}
			for _, op := range got {
				if _, reason, ok := strings.Cut(op, "!"); ok {
					classes[reason]++
				}
			}
		})
	}
	if out != "" {
		data, err := json.MarshalIndent(operands, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "operands.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, reason := range []string{lang.RangeBlockScalar, lang.RangeMultiLine, lang.RangeEscape, lang.RangeAlias,
		lang.RangeProperty, lang.RangeMerge, lang.RangeInterpolation, lang.RangeNotWritten} {
		if classes[reason] < 5 {
			t.Errorf("withheld %s: %d fixture operands, want at least 5", reason, classes[reason])
		}
	}
}

func lx55bJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// TestLX55bOtherFamiliesUnchanged holds B5 on fixtures: Kubernetes and
// Kustomize links carry no operands, nor does a remote link.
func TestLX55bOtherFamiliesUnchanged(t *testing.T) {
	rd := lx55bReader(t)
	tree := map[string]string{
		"k/kustomization.yaml":    "resources:\n  - deploy.yaml\n",
		"k/deploy.yaml":           "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  template:\n    spec:\n      volumes:\n        - name: c\n          configMap:\n            name: cfg\n",
		"k/cfg.yaml":              "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n",
		".github/workflows/w.yml": wf("  b:\n    runs-on: x\n    steps:\n      - uses: actions/checkout@v4\n"),
	}
	links := Links(lx55bRead(t, rd, tree))
	families := map[string]bool{}
	for _, link := range links {
		families[link.Family] = true
		if link.Operands != nil {
			t.Errorf("%s %s carries operands: %s", link.Family, link.Edge, lx55bJSON(link))
		}
	}
	if !families["kustomize"] || !families["github-actions"] {
		t.Fatalf("families %v, links %s", families, lx55bJSON(links))
	}
}

// TestLX55bEditProof holds B6: write a path that exists in the fixture tree
// at an operand's range, encoded for the operand's form, and re-read. The
// link's target is the new file, and every other row is identical except
// ranges at or after the edit, which shift by the length difference.
func TestLX55bEditProof(t *testing.T) {
	rd := lx55bReader(t)
	const dockerfile = "FROM scratch\n"
	cases := []struct {
		name, file, src string
		extra           map[string]string
		edge, role      string
		replacement     string // encoded for the form
		target          string // the new link target
	}{
		{"plain-context", "compose.yaml",
			"services:\n  web:\n    build: ./app\n  api:\n    build:\n      context: ./app\n      dockerfile: Dockerfile\n",
			map[string]string{"app/Dockerfile": dockerfile, "svc/Dockerfile": dockerfile},
			"build_dockerfile", "context", "./svc", "svc/Dockerfile"},
		{"single-context", "compose.yaml",
			"services:\n  web:\n    build:\n      context: './app'\n  api:\n    build: ./app\n",
			map[string]string{"app/Dockerfile": dockerfile, "it's/Dockerfile": dockerfile},
			"build_dockerfile", "context", "./it''s", "it's/Dockerfile"},
		{"double-dockerfile", "compose.yaml",
			"services:\n  web:\n    build:\n      context: ./app\n      dockerfile: \"Dockerfile\"\n  api:\n    build: ./app\n",
			map[string]string{"app/Dockerfile": dockerfile, "app/Dockerfile.long-name": dockerfile},
			"build_dockerfile", "dockerfile", "Dockerfile.long-name", "app/Dockerfile.long-name"},
		{"plain-include", "compose.yaml",
			"include:\n  - ./a.yaml\nservices:\n  web:\n    build: ./app\n",
			map[string]string{"a.yaml": "services:\n  a:\n    image: x\n", "sub/b.yaml": "services:\n  b:\n    image: x\n", "app/Dockerfile": dockerfile},
			"includes", "path", "./sub/b.yaml", "sub/b.yaml"},
		{"plain-uses", ".github/workflows/ci.yml",
			wf("  b:\n    runs-on: x\n    steps:\n      - uses: ./act\n      - uses: ./act\n"),
			map[string]string{"act/action.yml": lx55bAction, "tools/act/action.yml": lx55bAction},
			"uses_action", "path", "./tools/act", "tools/act/action.yml"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tree := map[string]string{c.file: c.src}
			for k, v := range c.extra {
				tree[k] = v
			}
			before := Links(lx55bRead(t, rd, tree))
			edited := -1
			var at *lang.SourceRange
			for i, link := range before {
				if link.From.Path != c.file || link.Edge != c.edge {
					continue
				}
				for _, op := range link.Operands {
					if op.Role == c.role && op.Range != nil {
						edited, at = i, op.Range
						break
					}
				}
				if edited >= 0 {
					break
				}
			}
			if edited < 0 {
				t.Fatalf("no ranged %s operand on %s: %s", c.role, c.edge, lx55bJSON(before))
			}
			old := c.src[at.StartByte:at.EndByte]
			tree[c.file] = c.src[:at.StartByte] + c.replacement + c.src[at.EndByte:]
			after := Links(lx55bRead(t, rd, tree))
			if len(after) != len(before) {
				t.Fatalf("%d links before, %d after", len(before), len(after))
			}
			delta := len(c.replacement) - len(old)
			found := false
			for _, link := range after {
				if link.To != nil && link.To.Path == c.target && link.Edge == c.edge {
					found = true
				}
			}
			if !found {
				t.Fatalf("no %s link to %s after the edit: %s", c.edge, c.target, lx55bJSON(after))
			}
			// Every other link is identical once shifted ranges are restored.
			want := map[string]int{}
			for i, link := range before {
				if i != edited {
					want[lx55bJSON(link)]++
				}
			}
			for _, link := range after {
				for j := range link.Operands {
					if r := link.Operands[j].Range; r != nil && r.StartByte > at.StartByte {
						shifted := *r
						shifted.StartByte -= delta
						shifted.EndByte -= delta
						shifted.Col, shifted.EndCol = lx55bCol(c.src, shifted.StartByte), lx55bCol(c.src, shifted.EndByte)
						link.Operands[j].Range = &shifted
					}
				}
				key := lx55bJSON(link)
				if want[key] > 0 {
					want[key]--
					continue
				}
				if link.To == nil || link.To.Path != c.target {
					t.Errorf("changed link %s", key)
				}
			}
			for key, n := range want {
				if n > 0 {
					t.Errorf("lost link %s", key)
				}
			}
		})
	}
}

// lx55bCol is the one-based byte column of offset in src (LF lines).
func lx55bCol(src string, offset int) uint64 {
	return uint64(offset - strings.LastIndexByte(src[:offset], '\n'))
}
