package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type exposureFixtureAmounts struct {
	Files    int
	Bytes    int64
	Symlinks int
	ByProof  []struct {
		Proof string
		Files int
		Bytes int64
	} `json:"by_proof"`
}

type exposureFixtureDirectory struct {
	exposureFixtureAmounts
	Directory   string
	ChainLength int    `json:"chain_length"`
	ChainStart  string `json:"chain_start"`
}

type exposureFixtureReport struct {
	Withheld         string
	Totals           *exposureFixtureAmounts
	Directories      []exposureFixtureDirectory
	GoPackages       []deps.NeedsGoPackageExposure `json:"go_packages"`
	DeclaredByReason []struct {
		Reason string
		Files  int
		Bytes  int64
	} `json:"declared_by_reason"`
}

func exposureFixture(t *testing.T) (string, int64) {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":                 "module example.com/needs\n\ngo 1.24\n\ntool example.com/needs/lib/tool\n",
		"main.go":                "package main\nimport (\n_ \"embed\"\n_ \"unsafe\"\n_ \"example.com/needs/lib/imported\"\n)\n//go:embed lib/embedded/color.txt\nvar color string\n//go:linkname hook example.com/needs/lib/linked.target\nfunc hook()\nfunc main() {}\n",
		"names.txt":              "lib/written/asset.txt\n",
		"lib/imported/pkg.go":    "package imported\n",
		"lib/embedded/color.txt": "blue\n",
		"lib/linked/pkg.go":      "package linked\nfunc target() {}\n",
		"lib/tool/main.go":       "package main\nfunc main() {}\n",
		"lib/entry/main.go":      "package main\nfunc main() {}\n",
		"lib/written/asset.txt":  "name\n",
		"lib/declared/a.txt":     "file\n",
		"lib/declared-more/b":    "also\n",
		"lib/testdata/stray":     "left\n",
	}
	var bytes int64
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(name, "lib/") {
			bytes += int64(len(body))
		}
	}
	return root, bytes
}

func TestNeedsExposureCommand(t *testing.T) {
	root, wantBytes := exposureFixture(t)
	declared := filepath.Join(t.TempDir(), "declared")
	if err := os.WriteFile(declared, []byte("lib/declared/a.txt\tdeclared bytes\nlib/declared-more/b\tdeclared bytes\nlib/imported/pkg.go\tredundant\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"needs", "-root", root, "-provider", "lib", "-check", "-written", "-entry", "lib/entry", "-declared", declared}
	base, stderr, code := runCmd(t, args...)
	if code != 1 || !strings.Contains(stderr, "verdict is fail") || strings.Contains(base, `"exposure"`) {
		t.Fatalf("check without exposure exit %d: %s\n%s", code, stderr, base)
	}
	out, stderr, code := runCmd(t, append(args, "-exposure")...)
	if code != 1 || !strings.Contains(stderr, "verdict is fail") {
		t.Fatalf("exposure check exit %d: %s\n%s", code, stderr, out)
	}
	schema, _, _ := runCmd(t, "schema", "needs")
	validate := schemaChecker(t, "needs", []byte(schema))
	if err := validate([]byte(out)); err != nil {
		t.Fatalf("exposure report failed schema: %v", err)
	}
	var report struct{ Exposure *exposureFixtureReport }
	if err := json.Unmarshal([]byte(out), &report); err != nil || report.Exposure == nil {
		t.Fatalf("missing exposure: %v\n%s", err, out)
	}
	exposure := report.Exposure
	if totals := exposure.Totals; totals == nil || totals.Files != 9 || totals.Bytes != wantBytes || totals.Symlinks != 0 {
		t.Fatalf("wrong exposure totals: %+v", totals)
	}
	want := map[string][2]string{
		"lib/imported":      {"import", "main.go"},
		"lib/embedded":      {"embed", "main.go"},
		"lib/linked":        {"linkname", "main.go"},
		"lib/tool":          {"tool line", "go.mod"},
		"lib/entry":         {"entry", "lib/entry"},
		"lib/written":       {"written path", "names.txt"},
		"lib/declared":      {"declared", ""},
		"lib/declared-more": {"declared", ""},
		"lib/testdata":      {"unexplained", ""},
	}
	var ranked []string
	for _, dir := range exposure.Directories {
		pair, ok := want[dir.Directory]
		if !ok || len(dir.ByProof) != 1 || dir.ByProof[0].Proof != pair[0] || dir.ByProof[0].Files != 1 || dir.ByProof[0].Bytes != dir.Bytes {
			t.Fatalf("directory proof %+v, wanted %v", dir, pair)
		}
		length := 0
		if pair[1] != "" {
			length = 1
		}
		if dir.ChainLength != length || dir.ChainStart != pair[1] {
			t.Errorf("directory chain %+v, wanted %d and %q", dir, length, pair[1])
		}
		delete(want, dir.Directory)
		ranked = append(ranked, dir.Directory)
	}
	if len(want) > 0 {
		t.Errorf("missing directories %v", want)
	}
	if wantRanked := []string{"lib/linked", "lib/entry", "lib/tool", "lib/imported", "lib/declared", "lib/declared-more", "lib/testdata", "lib/embedded", "lib/written"}; !slices.Equal(ranked, wantRanked) {
		t.Errorf("directory ranking %v, wanted %v", ranked, wantRanked)
	}
	if reasons := exposure.DeclaredByReason; len(reasons) != 1 || reasons[0].Reason != "declared bytes" || reasons[0].Files != 2 || reasons[0].Bytes != 10 {
		t.Errorf("wrong declaration reasons %+v", reasons)
	}
	if packages := exposure.GoPackages; len(packages) != 1 || packages[0].Directory != "lib/imported" ||
		packages[0].SideEffectImports != 1 || !packages[0].WrittenComplete || len(packages[0].WrittenNames) != 0 {
		t.Errorf("wrong Go package exposure %+v", packages)
	}
	if invalid := strings.Replace(out, `"proof": "embed"`, `"proof": "unit member"`, 1); invalid == out || validate([]byte(invalid)) == nil {
		t.Error("schema accepted a kept reason that cannot be a first step")
	}
	if repeat, _, _ := runCmd(t, append(args, "-exposure")...); repeat != out {
		t.Error("exposure rerun differs")
	}
	if _, stderr, code := runCmd(t, "needs", "-root", root, "-provider", "lib", "-exposure"); code != 2 || !strings.Contains(stderr, "-exposure needs -check") {
		t.Errorf("-exposure alone: exit %d, %s", code, stderr)
	}
}

func TestNeedsExposureWithheld(t *testing.T) {
	root, _ := exposureFixture(t)
	out, stderr, code := runCmd(t, "needs", "-root", root, "-provider", "lib", "-check", "-exposure", "-consumer", ".")
	if code != 1 || !strings.Contains(stderr, "verdict is unproven") {
		t.Fatalf("unproven exposure exit %d: %s", code, stderr)
	}
	schema, _, _ := runCmd(t, "schema", "needs")
	validate := schemaChecker(t, "needs", []byte(schema))
	assertWithheld := func(payload []byte) {
		t.Helper()
		if err := validate(payload); err != nil {
			t.Fatal(err)
		}
		var row struct{ Exposure *exposureFixtureReport }
		if err := json.Unmarshal(payload, &row); err != nil || row.Exposure == nil || row.Exposure.Withheld != "unproven" || row.Exposure.Totals != nil || len(row.Exposure.Directories) != 0 || len(row.Exposure.GoPackages) != 0 {
			t.Errorf("bad withheld exposure: %v\n%s", err, payload)
		}
	}
	assertWithheld([]byte(out))
	var request needsRequest
	if err := json.Unmarshal([]byte(`{"options":{"Provider":"lib","OnUnknown":"refuse","Check":true,"Exposure":true}}`), &request); err != nil {
		t.Fatal(err)
	}
	killed, err := json.Marshal(needsKilled(request, "deadline exceeded"))
	if err != nil {
		t.Fatal(err)
	}
	assertWithheld(killed)
}
