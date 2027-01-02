package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/export"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestSBOMT27InventoryProjection(t *testing.T) {
	root := t.TempDir()
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	commit := strings.Repeat("c", 40)
	write(t, root, "Dockerfile", "FROM registry.example/team/base:v2@sha256:"+a+" AS tagged\n"+
		"FROM registry.example/team/base@sha256:"+b+" AS pinned\n"+
		"FROM example/app:v1 AS short\nFROM registry.example/untagged AS raw\nFROM scratch\n")
	write(t, root, "nested/Dockerfile", "ARG BASE=registry.example/derived:v3\nFROM $BASE\n")
	write(t, root, ".github/workflows/ci.yml", "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n"+
		"      - uses: Example/Action@"+commit+"\n"+
		"      - uses: example/checkout/subdir@refs/tags/v2\n")
	write(t, root, "Chart.yaml", "apiVersion: v2\nname: test\nversion: 1.0.0\ndependencies:\n"+
		"  - name: chart\n    version: ~1.2.3\n    repository: https://charts.example.test\n")
	write(t, root, "main.tf", `module "known" {
  source = "git::https://fixture-user:withheld-userinfo@example.test/mod.git?ref=v1"
}
module "credential_shaped" {
  source = "git@fixture.example:withheld-locator"
}
`)
	write(t, root, "main.go", "package main\nimport _ \"example.invalid/module/pkg\"\n")
	inventoryWire, _, code := runCmd(t, "inventory", "-root", root)
	if code != 0 {
		t.Fatalf("inventory exit %d", code)
	}
	var inventory inventoryReport
	if err := json.Unmarshal([]byte(inventoryWire), &inventory); err != nil {
		t.Fatal(err)
	}
	written := map[string]view.InputSite{}
	imageFields := false
	for _, entry := range inventory.Inputs {
		written[entry.Reference] = entry.Source
		if strings.HasPrefix(entry.Reference, "registry.example/team/base:v2@") {
			data, err := json.Marshal(entry)
			if err != nil {
				t.Fatal(err)
			}
			imageFields = strings.Contains(string(data), `"registry":"registry.example"`) &&
				strings.Contains(string(data), `"repository":"team/base"`)
		}
	}
	if !imageFields {
		t.Error("inventory lacks the written registry and repository")
	}

	wire, stderr, code := runCmd(t, "sbom", "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("sbom exit %d: %s", code, stderr)
	}
	if strings.Contains(wire, "withheld-userinfo") || strings.Contains(wire, "withheld-locator") {
		t.Fatal("bill exposed credential-shaped input")
	}
	if strings.Contains(wire, `"dependencies"`) || strings.Contains(wire, "example.invalid/module") {
		t.Fatal("bill crossed the inventory scope")
	}
	var doc struct {
		BomFormat    string `json:"bomFormat"`
		SpecVersion  string `json:"specVersion"`
		Compositions []struct{ Aggregate string }
		Components   []struct {
			BOMRef              string `json:"bom-ref"`
			Name, Version, PURL string
			Hashes              []struct{ Alg, Content string }
			Evidence            struct {
				Occurrences []struct {
					Location string
					Line     int
				}
			}
			Properties []struct{ Name, Value string }
		}
	}
	if err := json.Unmarshal([]byte(wire), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.BomFormat != "CycloneDX" || doc.SpecVersion != "1.6" || len(doc.Compositions) != 1 || doc.Compositions[0].Aggregate != "incomplete" {
		t.Fatal("bill does not disclose the incomplete inventory scope")
	}
	seen := map[string]bool{}
	for _, component := range doc.Components {
		var reference, pin, purlReason string
		var traced bool
		for _, property := range component.Properties {
			switch property.Name {
			case "fathom:reference":
				reference = property.Value
			case "fathom:pin-class":
				pin = property.Value
			case "fathom:purl-reason":
				purlReason = property.Value
			case "fathom:source-site":
				var site view.InputSite
				if err := json.Unmarshal([]byte(property.Value), &site); err != nil {
					t.Fatal(err)
				}
				traced = true
				if site.Line < 1 {
					t.Errorf("invalid source site %+v", site)
				}
			}
		}
		site, ok := written[reference]
		if !ok || !traced || len(component.Evidence.Occurrences) != 1 || component.BOMRef == "" {
			t.Fatalf("component has no inventory trace for %q", reference)
		}
		occurrence := component.Evidence.Occurrences[0]
		if occurrence.Location != site.Path || occurrence.Line != site.Line {
			t.Errorf("occurrence %+v differs from inventory site %+v", occurrence, site)
		}
		seen[reference] = true
		switch {
		case strings.HasPrefix(reference, "registry.example/team/base:v2@"):
			if component.Version != "v2" || pin != "digest" || len(component.Hashes) != 1 ||
				component.Hashes[0].Alg != "SHA-256" || component.Hashes[0].Content != a {
				t.Error("a written tag or its independent hash was lost")
			}
			if component.PURL != "pkg:docker/team/base@sha256:"+a+"?repository_url=registry.example" {
				t.Errorf("unexpected package URL %q", component.PURL)
			}
		case strings.HasPrefix(reference, "registry.example/team/base@"):
			if component.Version != "sha256:"+b || len(component.Hashes) != 1 || component.Hashes[0].Content != b {
				t.Error("digest-only image lost its written version")
			}
		case reference == "registry.example/untagged":
			if component.Version != "" {
				t.Error("untagged image gained an implied version")
			}
		case reference == "example/app:v1":
			if component.Version != "v1" || component.PURL != "" || purlReason != "registry-not-written" {
				t.Error("unwritten registry was normalized into a package URL")
			}
		case strings.HasPrefix(reference, "Example/Action@"):
			if component.PURL != "pkg:github/example/action@"+commit {
				t.Errorf("unexpected action package URL %q", component.PURL)
			}
		}
	}
	if len(seen) != len(written)-1 {
		t.Fatalf("projected %d inventory references, want %d after credential withholding", len(seen), len(written)-1)
	}
	if repeated, _, code := runCmd(t, "sbom", "-root", root); code != 0 || repeated != wire {
		t.Fatal("bill bytes changed on repeat")
	}
	pinProvenanceForGolden(t)
	pinned, _, _ := runCmd(t, "sbom", "-root", root)
	checkGolden(t, "sbom.json", []byte(pinned))
}

func TestSBOMEmptyTreeIsComplete(t *testing.T) {
	wire, stderr, code := runCmd(t, "sbom", "-root", t.TempDir())
	if code != 0 || stderr != "" || !strings.Contains(wire, `"aggregate": "complete"`) {
		t.Fatalf("empty tree did not report complete scope, exit %d: %s", code, stderr)
	}
}

func TestSBOMCompositionRequiresCompleteInputEvidence(t *testing.T) {
	states := map[string]string{"dockerfile": "proven", "docker-compose": "partial", "helm": "proven"}
	chart := lang.Result{Dialect: "helm", Symbols: []lang.Symbol{{Kind: "HelmChart"}}}
	cases := []struct {
		name string
		file view.FileResult
		skip string
		want string
	}{
		{name: "empty"},
		{name: "clean", file: view.FileResult{Path: "Dockerfile", Result: lang.Result{Dialect: "dockerfile"}}},
		{name: "clean-nested", file: view.FileResult{Path: "nested/Dockerfile", Result: lang.Result{Dialect: "dockerfile"}}},
		{name: "skip", file: view.FileResult{Path: "Dockerfile", Result: lang.Result{Skipped: "generated"}}, want: "generated"},
		{name: "deadline", file: view.FileResult{Path: "Dockerfile", Err: "time-limit"}, want: "time-limit"},
		{name: "incomplete", file: view.FileResult{Path: "Dockerfile", Result: lang.Result{Incomplete: true}}, want: "read-incomplete"},
		{name: "go", file: view.FileResult{Path: "main.go", Result: lang.Result{Dialect: "go"}}, want: "outside-inventory-dialects"},
		{name: "python", file: view.FileResult{Path: "main.py", Result: lang.Result{Dialect: "python"}}, want: "outside-inventory-dialects"},
		{name: "limit", skip: "inventory-limit", want: "inventory-limit"},
		{name: "unknown", file: view.FileResult{Path: "build.unknown"}, want: "outside-inventory-dialects"},
		{name: "partial", file: view.FileResult{Path: "compose.yml", Result: lang.Result{Dialect: "docker-compose"}}, want: "input-capability-unproven"},
		{name: "chart", file: view.FileResult{Path: "service/Chart.yaml", Result: chart}},
		{name: "chart-no-declaration", file: view.FileResult{Path: "Chart.yaml", Result: lang.Result{Dialect: "helm"}}, want: "input-capability-unproven"},
		{name: "helm-values", file: view.FileResult{Path: "values.yaml", Result: lang.Result{Dialect: "helm"}}, want: "input-capability-unproven"},
		{name: "helm-template", file: view.FileResult{Path: "templates/worker.yaml", Result: lang.Result{Dialect: "helm"}}, want: "input-capability-unproven"},
		{name: "legacy-chart", file: view.FileResult{Path: "requirements.yaml", Result: chart}, want: "input-capability-unproven"},
		{name: "metadata", file: view.FileResult{Path: ".git", Err: "vcs-metadata"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var files []view.FileResult
			if tc.file.Path != "" {
				files = append(files, tc.file)
			}
			var skips []linkSkip
			if tc.skip != "" {
				skips = append(skips, linkSkip{Path: ".", Reason: tc.skip})
			}
			doc := export.BuildCycloneDX(sbomInput(nil, files, skips, states))
			want := "complete"
			if tc.want != "" {
				want = "incomplete"
			}
			if got := doc.Compositions[0].Aggregate; got != want {
				t.Fatalf("aggregate = %q, want %q", got, want)
			}
			var reasons []string
			for _, item := range doc.Metadata.Properties {
				if item.Name != "fathom:coverage-stop" {
					continue
				}
				var stop linkSkip
				if err := json.Unmarshal([]byte(item.Value), &stop); err != nil {
					t.Fatal(err)
				}
				reasons = append(reasons, stop.Reason)
			}
			if len(reasons) > 1 || strings.Join(reasons, "") != tc.want {
				t.Fatalf("coverage reasons = %v, want %q", reasons, tc.want)
			}
		})
	}
}

func TestSBOMCredentialShapesStayOutOfWire(t *testing.T) {
	const token = "private-fixture-value"
	cases := []struct {
		name, reference string
		withheld        bool
	}{
		{"https userinfo", "https://reader:" + token + "@fixture.example/mod", true},
		{"ssh userinfo", token + "@fixture.example:module", true},
		{"query token", "https://fixture.example/mod?token=" + token, true},
		{"clean registry locator", "example/module/provider", false},
		{"clean VCS locator", "git::https://fixture.example/mod", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item := view.InventoryEntry{
				Kind: view.InputTerraformModule, Reference: tc.reference, PinClass: "unknown",
				Source: view.InputSite{Path: "main.tf", Entity: "module.example", Fact: "terraform.module.source", Line: 2},
			}
			doc := export.BuildCycloneDX(sbomInput([]view.InventoryEntry{item}, nil, nil, nil))
			wire, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(wire), token) {
				t.Fatal("bill exposed credential-shaped input")
			}
			want := "0"
			if tc.withheld {
				want = "1"
				if len(doc.Components) != 0 || doc.Compositions[0].Aggregate != "incomplete" {
					t.Fatalf("credential-shaped input was admitted: %s", wire)
				}
			} else if len(doc.Components) != 1 || doc.Components[0].Name != tc.reference {
				t.Fatalf("clean input was withheld: %s", wire)
			}
			matched := false
			for _, property := range doc.Metadata.Properties {
				matched = matched || property == (export.BOMProperty{Name: "fathom:withheld-count", Value: want})
			}
			if !matched {
				t.Fatalf("expected withheld count %s: %s", want, wire)
			}
		})
	}
}

func TestSBOMTreeCreationOrder(t *testing.T) {
	for _, kind := range []struct{ path, contents string }{
		{"Dockerfile", "FROM registry.example/base:v1\n"},
		{"compose.yml", "services:\n  demo:\n    image: registry.example/base:v1\n"},
		{"Chart.yaml", "apiVersion: v2\nname: test\nversion: 1.0.0\ndependencies:\n  - name: dep\n    version: 1.0.0\n"},
		{"main.tf", "module \"example\" {\n  source = \"example/team/module\"\n}\n"},
		{"main.go", "package example\n"},
	} {
		t.Run(kind.path, func(t *testing.T) {
			dirs := []string{"a", "b", "c"}
			var first string
			for order := range len(dirs) {
				root := t.TempDir()
				for i := range len(dirs) {
					dir := dirs[(order+i)%len(dirs)]
					write(t, root, dir+"/"+kind.path, kind.contents)
				}
				wire, stderr, code := runCmd(t, "sbom", "-root", root)
				if code != 0 {
					t.Fatalf("sbom exit %d in order %d: %s", code, order, stderr)
				}
				if order == 0 {
					first = wire
				} else if wire != first {
					t.Fatal("bill bytes changed with tree creation order")
				}
			}
		})
	}
}

func TestSBOMKeepsWrittenActionRefsAndBlake3Hash(t *testing.T) {
	root := t.TempDir()
	commit := "0123456789abcdef0123456789abcdef01234567"
	digest := strings.Repeat("a", 64)
	write(t, root, ".github/workflows/ci.yml", "on: push\njobs:\n"+
		"  reuse:\n    uses: example/.github/.github/workflows/reuse.yml@"+commit+"\n"+
		"  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: example/build@refs/tags/build#1\n")
	write(t, root, "Dockerfile", "FROM registry.example/team/base@blake3:"+digest+"\n")

	wire, stderr, code := runCmd(t, "sbom", "-root", root)
	if code != 0 {
		t.Fatalf("sbom exit %d: %s", code, stderr)
	}
	var doc export.BOM
	if err := json.Unmarshal([]byte(wire), &doc); err != nil {
		t.Fatal(err)
	}
	byName := map[string]export.BOMComponent{}
	for _, component := range doc.Components {
		byName[component.Name] = component
	}
	if len(doc.Components) != 3 {
		t.Fatalf("components = %d, want all three written references", len(doc.Components))
	}
	if got := byName["build"]; got.Version != "refs/tags/build#1" || got.PURL != "pkg:github/example/build@build%231" {
		t.Errorf("tag lost its written pin or package URL: %+v", got)
	}
	if got := byName[".github"]; got.Version != commit ||
		got.PURL != "pkg:github/example/.github@"+commit+"#.github/workflows/reuse.yml" {
		t.Errorf("reusable workflow lost its written commit or package URL: %+v", got)
	}
	if got := byName["team/base"]; got.Version != "blake3:"+digest ||
		got.PURL != "pkg:docker/team/base@blake3:"+digest+"?repository_url=registry.example" ||
		len(got.Hashes) != 1 || got.Hashes[0] != (export.BOMHash{Alg: "BLAKE3", Content: digest}) {
		t.Errorf("image lost its written digest, hash or package URL: %+v", got)
	}
}

func TestSBOMPreservesWrittenPinWhenWorkflowPURLIsWithheld(t *testing.T) {
	root := t.TempDir()
	commit := "0123456789abcdef0123456789abcdef01234567"
	write(t, root, ".github/workflows/ci.yml", "on: push\njobs:\n"+
		"  reuse:\n    uses: example/.github/.github/workflows/ci+lint.yml@"+commit+"\n"+
		"  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: example/build@refs/tags/#build\n")

	wire, stderr, code := runCmd(t, "sbom", "-root", root)
	if code != 0 {
		t.Fatalf("sbom exit %d: %s", code, stderr)
	}
	var doc export.BOM
	if err := json.Unmarshal([]byte(wire), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Components) != 2 {
		t.Fatalf("components = %d, want both written references", len(doc.Components))
	}
	byVersion := map[string]export.BOMComponent{}
	for _, component := range doc.Components {
		byVersion[component.Version] = component
	}
	workflow, ok := byVersion[commit]
	reason := export.BOMProperty{Name: "fathom:purl-reason", Value: "locator-form-not-admitted"}
	if !ok || workflow.PURL != "" || !slices.Contains(workflow.Properties, reason) {
		t.Errorf("workflow lost its written commit or PURL withholding reason: %+v", workflow)
	}
	tag := byVersion["refs/tags/#build"]
	if tag.PURL != "pkg:github/example/build@%23build" {
		t.Errorf("tag lost its written pin or eligible package URL: %+v", tag)
	}
}

func TestSBOMWithholdsCredentialShapeAtPathSegment(t *testing.T) {
	token := "ghp_" + strings.Repeat("a1", 18)
	for _, tc := range []struct{ name, reference string }{
		{"standalone", token},
		{"within-locator", "example.test/" + token + "/module"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "main.tf", "module \"fixture\" {\n  source = \""+tc.reference+"\"\n}\n")
			inventory := runUnredacted(t, cmdInventory, root)
			if !strings.Contains(inventory, tc.reference) {
				t.Fatal("the synthetic credential shape did not reach the SBOM boundary")
			}
			wire := runUnredacted(t, cmdSBOM, root)
			if strings.Contains(wire, token) {
				t.Fatal("SBOM wire contained the full synthetic token")
			}
			var doc export.BOM
			if err := json.Unmarshal([]byte(wire), &doc); err != nil {
				t.Fatal(err)
			}
			if len(doc.Components) != 0 || doc.Compositions[0].Aggregate != "incomplete" ||
				!strings.Contains(wire, "credential-shaped-reference") {
				t.Fatal("SBOM failed to disclose one individually withheld reference")
			}
		})
	}
}

func TestSBOMWithholdsAWSShapeAndKeepsOrdinaryLocator(t *testing.T) {
	root := t.TempDir()
	token := "AKIA" + "QX7TR2MZ9WLC4JDB"
	sensitive := "example.test/" + token + "/module"
	const ordinary = "example.test/ordinary/module"
	write(t, root, "main.tf",
		"module \"sensitive\" {\n  source = \""+sensitive+"\"\n}\n"+
			"module \"ordinary\" {\n  source = \""+ordinary+"\"\n}\n")
	inventory := runUnredacted(t, cmdInventory, root)
	if !strings.Contains(inventory, sensitive) || !strings.Contains(inventory, ordinary) {
		t.Fatal("both controls must reach the SBOM boundary")
	}
	wire := runUnredacted(t, cmdSBOM, root)
	if strings.Contains(wire, token) {
		t.Fatal("SBOM wire contained the synthetic credential")
	}
	var doc export.BOM
	if err := json.Unmarshal([]byte(wire), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Components) != 1 || doc.Components[0].Name != ordinary {
		t.Fatal("the adjacent ordinary locator must be the only component")
	}
	var withheld []export.BOMProperty
	for _, property := range doc.Metadata.Properties {
		if property.Name == "fathom:withheld" {
			withheld = append(withheld, property)
		}
	}
	const expected = `{"source":{"path":"main.tf","line":2},"reason":"credential-shaped-reference"}`
	if len(withheld) != 1 || withheld[0].Value != expected || doc.Compositions[0].Aggregate != "incomplete" {
		t.Fatalf("missing per-occurrence withholding evidence: %v", withheld)
	}
}

// runUnredacted calls a command past the redaction of run's output, so a value
// reaches the test as the command itself wrote it.
func runUnredacted(t *testing.T, cmd func(context.Context, []string, io.Writer) error, root string) string {
	t.Helper()
	var out bytes.Buffer
	if err := cmd(context.Background(), []string{"-root", root}, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestSBOMWithholdsCredentialShapedProviderEntity(t *testing.T) {
	root := t.TempDir()
	token := "xoxb-" + strings.Repeat("demo-", 3) + "shape"
	const ordinary = "example.test/team/example"
	write(t, root, "main.tf", "terraform {\n  required_providers {\n    "+token+" = {}\n"+
		"    ordinary = { source = \""+ordinary+"\" }\n  }\n}\n")

	inventory, _, code := runCmd(t, "inventory", "-root", root)
	var source inventoryReport
	if code != 0 || json.Unmarshal([]byte(inventory), &source) != nil {
		t.Fatal("inventory did not read the provider control")
	}
	matches := 0
	for _, entry := range source.Inputs {
		if entry.Reference == "hashicorp/"+token && strings.Contains(entry.Source.Entity, token) {
			matches++
		}
	}
	if matches != 1 {
		t.Fatal("the implied provider reference and source entity must reach the SBOM boundary")
	}
	doc := readSBOMCredentialControl(t, root, token)
	if len(doc.Components) != 1 || doc.Components[0].Name != ordinary {
		t.Fatal("the adjacent ordinary provider must be the only component")
	}
	want := export.BOMProperty{Name: "fathom:withheld", Value: `{"source":{"path":"main.tf","line":3},"reason":"credential-shaped-reference"}`}
	assertSBOMWithheldReceipt(t, doc, want)
}

func TestSBOMCredentialShapedPathStaysOutOfWire(t *testing.T) {
	root := t.TempDir()
	token := "xoxb-" + strings.Repeat("demo-", 3) + "shape"
	write(t, root, token+".tf", "module \"example\" {\n  source = \"example.test/team/example\"\n}\n")

	inventory, _, code := runCmd(t, "inventory", "-root", root)
	if code != 0 || !strings.Contains(inventory, token+".tf") {
		t.Fatal("the path control must reach the SBOM boundary")
	}
	doc := readSBOMCredentialControl(t, root, token)
	if len(doc.Components) != 0 {
		t.Fatal("the credential-shaped occurrence must be withheld")
	}
	want := export.BOMProperty{Name: "fathom:withheld", Value: `{"source":{"line":2},"reason":"credential-shaped-evidence"}`}
	assertSBOMWithheldReceipt(t, doc, want)
	assertSBOMWithheldInputPath(t, doc)
}

// A withheld input path says why it is absent.
func assertSBOMWithheldInputPath(t *testing.T, doc export.BOM) {
	t.Helper()
	for _, p := range doc.Metadata.Properties {
		if p.Name != "fathom:provenance" {
			continue
		}
		var header provenance
		if err := json.Unmarshal([]byte(p.Value), &header); err != nil {
			t.Fatal(err)
		}
		if len(header.Trees) != 1 || header.Trees[0].Inputs == nil || len(*header.Trees[0].Inputs) != 1 {
			t.Fatalf("provenance does not list the one input: %s", p.Value)
		}
		if in := (*header.Trees[0].Inputs)[0]; in.Path != "" || in.PathUnknown != "credential-shaped-path" || in.Digest == "" {
			t.Fatalf("withheld input path carries no reason: %+v", in)
		}
		return
	}
	t.Fatal("the bill has no provenance property")
}

func readSBOMCredentialControl(t *testing.T, root, token string) export.BOM {
	t.Helper()
	wire, stderr, code := runCmd(t, "sbom", "-root", root)
	if code != 0 {
		t.Fatalf("sbom exit %d: %s", code, stderr)
	}
	if strings.Contains(wire, token) {
		t.Fatal("SBOM wire contained the synthetic credential shape")
	}
	var doc export.BOM
	if err := json.Unmarshal([]byte(wire), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Compositions[0].Aggregate != "incomplete" {
		t.Fatal("the withheld occurrence must make coverage incomplete")
	}
	return doc
}

func assertSBOMWithheldReceipt(t *testing.T, doc export.BOM, want export.BOMProperty) {
	t.Helper()
	found := 0
	for _, receipt := range doc.Metadata.Properties {
		if receipt.Name == "fathom:withheld" {
			found++
			if receipt != want {
				t.Fatal("withholding receipt must carry only the safe location and closed reason")
			}
		}
	}
	if found != 1 {
		t.Fatalf("withholding receipts = %d, want 1", found)
	}
}

func TestSBOMCryptoAddsComponentsOnlyWithTheFlag(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.py", "import hashlib\nhashlib.sha256(b'')\nhashlib.new(name)\n")

	plain, _, _ := runCmd(t, "sbom", "-root", root)
	if strings.Contains(plain, "cryptographic-asset") || strings.Contains(plain, "fathom:crypto") {
		t.Fatalf("sbom without -crypto reports cryptography:\n%s", plain)
	}
	wire, stderr, code := runCmd(t, "sbom", "-crypto", "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("sbom -crypto exit %d: %s", code, stderr)
	}
	for _, want := range []string{`"bom-ref": "fathom:crypto:sha256"`, `"offset": 1`, `\"reason\":\"algorithm-computed\",\"count\":1`} {
		if !strings.Contains(wire, want) {
			t.Fatalf("missing %s:\n%s", want, wire)
		}
	}
}
