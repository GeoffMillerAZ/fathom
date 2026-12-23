package iac_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func readOf(t *testing.T, fsys fs.FS, dir string) *iac.ModuleInterface {
	t.Helper()
	got, err := iac.ReadModuleInterface(context.Background(), fsys, dir)
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	return got
}

func diffSource(t *testing.T, base, head string) *iac.InterfaceDiff {
	t.Helper()
	fsys := mapModule(map[string]string{"a/main.tf": base, "b/main.tf": head})
	return iac.DiffModuleInterface(readOf(t, fsys, "a"), readOf(t, fsys, "b"))
}

func TestDiffModuleInterfaceClassesEachChange(t *testing.T) {
	const v = "variable \"a\" {\n  type = object({ x = string })\n  default = null\n}\n"
	for _, c := range []struct {
		name, base, head string
		class            iac.InterfaceClass
		changes          []string
	}{
		{"same", v, "# c\nvariable \"a\" {\n  type = object({\n    x = string # c\n  })\n  default = {}\n}\n", "compatible", []string{}},
		{"input removed", v, "", "breaking", []string{"input a removed breaking"}},
		{"required added", "", "variable \"a\" {}\n", "breaking", []string{"input a added-required breaking"}},
		{"optional added", "", "variable \"a\" { default = 1 }\n", "compatible", []string{"input a added-optional compatible"}},
		{"default lost", "variable \"a\" { default = 1 }\n", "variable \"a\" {}\n", "breaking", []string{"input a default-removed breaking"}},
		{"default gained", "variable \"a\" {}\n", "variable \"a\" { default = 1 }\n", "compatible", []string{"input a default-added compatible"}},
		{"renamed", "variable \"a\" {}\n", "variable \"b\" {}\n", "breaking", []string{"input a removed breaking", "input b added-required breaking"}},
		{"output added", "", "output \"o\" { value = 1 }\n", "compatible", []string{"output o added compatible"}},
		{"output removed", "output \"o\" { value = 1 }\n", "", "breaking", []string{"output o removed breaking"}},
		{"type inside", v, "variable \"a\" {\n  type = object({ x = number })\n  default = null\n}\n", "unknown", []string{"input a type-changed unknown"}},
		{"nullable", "variable \"a\" {}\n", "variable \"a\" { nullable = false }\n", "unknown", []string{"input a nullable-changed unknown"}},
		{"validation", "variable \"a\" {}\n", "variable \"a\" {\n  validation {\n    condition = var.a != 1\n    error_message = \"m\"\n  }\n}\n", "unknown", []string{"input a validation-changed unknown"}},
		{"ephemeral", "variable \"a\" {}\n", "variable \"a\" { ephemeral = true }\n", "unknown", []string{"input a ephemeral-changed unknown"}},
		{"input sensitive", "variable \"a\" {}\n", "variable \"a\" { sensitive = true }\n", "compatible", []string{"input a sensitive-changed compatible"}},
		{"output sensitive", "output \"o\" { value = 1 }\n", "output \"o\" {\n  value = 1\n  sensitive = true\n}\n", "unknown", []string{"output o sensitive-changed unknown"}},
		{"lost default and type", "variable \"a\" {\n  type = string\n  default = \"\"\n}\n", "variable \"a\" { type = number }\n", "breaking", []string{"input a default-removed breaking", "input a type-changed unknown"}},
	} {
		got := diffSource(t, "locals {}\n"+c.base, "locals {}\n"+c.head)
		changes := []string{}
		for _, ch := range got.Changes {
			changes = append(changes, ch.Kind+" "+ch.Name+" "+ch.Change+" "+string(ch.Class))
		}
		if got.Class != c.class || !reflect.DeepEqual(changes, c.changes) {
			t.Errorf("%s: %s %q, want %s %q", c.name, got.Class, changes, c.class, c.changes)
		}
	}
}

func TestDiffModuleInterfaceClassesProviderRequirements(t *testing.T) {
	const v = "variable \"a\" {}\n"
	const req = "terraform {\n  required_version = \">= 1.3\"\n  required_providers {\n    aws = {\n      source = \"hashicorp/aws\"\n      version = \"~> 5.0\"\n      configuration_aliases = [aws.replica]\n    }\n  }\n}\nprovider \"google\" {\n  alias = \"west\"\n}\n"
	const moved = "provider \"google\" { alias = \"west\" }\nterraform {\n  required_providers {\n    aws = { configuration_aliases = [ aws.replica ], version = \"~> 5.0\", source = \"hashicorp/aws\" } # c\n  }\n}\nterraform { required_version = \">= 1.3\" }\n"
	entry := func(body string) string {
		return "terraform {\n  required_providers {\n    aws = " + body + "\n  }\n}\n"
	}
	for _, c := range []struct {
		name, base, head string
		class            iac.InterfaceClass
		changes          []string
	}{
		{"reformatted and moved", req, moved, "compatible", []string{}},
		{"alias added", entry(`{ source = "hashicorp/aws" }`), entry(`{ source = "hashicorp/aws", configuration_aliases = [aws.replica] }`), "breaking", []string{"configuration-alias aws.replica added breaking"}},
		{"alias removed", entry(`{ configuration_aliases = [aws.a, aws.b] }`), entry(`{ configuration_aliases = [aws.a] }`), "unknown", []string{"configuration-alias aws.b removed unknown"}},
		{"entry with alias added", "", entry(`{ source = "hashicorp/aws", configuration_aliases = [aws.replica] }`), "breaking", []string{"configuration-alias aws.replica added breaking", "required-provider aws added unknown"}},
		{"entry removed", entry(`"~> 5.0"`), "", "unknown", []string{"required-provider aws removed unknown"}},
		{"constraint changed", entry(`{ version = "~> 5.0" }`), entry(`{ version = "~> 6.0" }`), "unknown", []string{"required-provider aws changed unknown"}},
		{"constraint added", entry(`{ source = "hashicorp/aws" }`), entry(`{ source = "hashicorp/aws", version = "~> 6.0" }`), "unknown", []string{"required-provider aws changed unknown"}},
		{"source changed", entry(`{ source = "hashicorp/aws" }`), entry(`{ source = "example/aws" }`), "unknown", []string{"required-provider aws changed unknown"}},
		{"legacy constraint changed", entry(`"~> 5.0"`), entry(`"~> 6.0"`), "unknown", []string{"required-provider aws changed unknown"}},
		{"provider block added", "", "provider \"aws\" { region = \"us-east-1\" }\n", "unknown", []string{"provider-block aws added unknown"}},
		{"provider block removed", "provider \"aws\" {}\nprovider \"aws\" { alias = \"b\" }\n", "provider \"aws\" {}\n", "unknown", []string{"provider-block aws.b removed unknown"}},
		{"required_version added", "", "terraform { required_version = \">= 1.5\" }\n", "unknown", []string{"required-version terraform added unknown"}},
		{"required_version changed", "terraform { required_version = \">= 1.3\" }\n", "terraform { required_version = \">= 1.5\" }\n", "unknown", []string{"required-version terraform changed unknown"}},
	} {
		got := diffSource(t, v+c.base, v+c.head)
		changes := []string{}
		for _, ch := range got.Changes {
			changes = append(changes, ch.Kind+" "+ch.Name+" "+ch.Change+" "+string(ch.Class))
		}
		if got.Class != c.class || !reflect.DeepEqual(changes, c.changes) {
			t.Errorf("%s: %s %q, want %s %q", c.name, got.Class, changes, c.class, c.changes)
		}
		out, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{"1.3", "1.5", "5.0", "6.0", "hashicorp", "example/", "us-east-1"} {
			if strings.Contains(string(out), text) {
				t.Errorf("%s: output holds %q: %s", c.name, text, out)
			}
		}
	}
}

func TestDiffModuleInterfaceReadsUnknownForWhatItDidNotRead(t *testing.T) {
	const gone = "variable \"a\" {}\n"
	fsys := mapModule(map[string]string{"a/main.tf": gone, "b/main.tf": "", "b/override.tf": ""})
	whole, partial := readOf(t, fsys, "a"), readOf(t, fsys, "b")
	for _, d := range []*iac.InterfaceDiff{iac.DiffModuleInterface(whole, partial), iac.DiffModuleInterface(partial, whole)} {
		if d.Class != iac.InterfaceUnknown || len(d.Changes) != 1 || d.Changes[0].Class != iac.InterfaceUnknown || len(d.BasePartial)+len(d.Partial) != 1 {
			t.Errorf("partial: %+v", d)
		}
	}
	// A value that did not come from the reader holds no type or validation to compare.
	hand := &iac.ModuleInterface{Inputs: []iac.ModuleInput{{Name: "a", Required: true, Type: "unset", Sensitive: "false", Nullable: "true"}}}
	for _, d := range []*iac.InterfaceDiff{iac.DiffModuleInterface(hand, whole), iac.DiffModuleInterface(nil, whole)} {
		if d.Class == iac.InterfaceCompatible {
			t.Errorf("unread: %+v", d)
		}
	}
}

type oracleVerdict struct {
	Full    bool `json:"full_fails"`
	Minimal bool `json:"minimal_fails"`
}

type oracleChange struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Change string `json:"change"`
	oracleVerdict
}

type oraclePair struct {
	Old     string `json:"old"`
	New     string `json:"new"`
	Changed bool   `json:"changed"`
	oracleVerdict
	Breaking []oracleChange `json:"breaking"`
}

type tally struct{ pairs, changed, fail, pass, lost, unknown, partial, compatible int }

// gradePairs holds DiffModuleInterface to the terraform validate answers in answers, whose folders are under root.
func gradePairs(t *testing.T, root, answers string) tally {
	t.Helper()
	raw, err := os.ReadFile(answers)
	if err != nil {
		t.Fatal(err)
	}
	var pairs []oraclePair
	if err := json.Unmarshal(raw, &pairs); err != nil {
		t.Fatal(err)
	}
	fsys := os.DirFS(root)
	var n tally
	for _, p := range pairs {
		if !p.Changed {
			continue
		}
		d := iac.DiffModuleInterface(readOf(t, fsys, p.Old), readOf(t, fsys, p.New))
		n.pairs++
		n.changed++
		if p.Full || p.Minimal {
			n.fail++
		} else {
			n.pass++
		}
		want, got := []string{}, []string{}
		lost := false
		for _, c := range p.Breaking {
			want = append(want, c.Kind+" "+c.Name+" "+c.Change)
			lost = lost || c.Change == "default-removed"
			if c.Change == "removed" && !c.Full {
				t.Errorf("%s: %s %s removed alone passes the full caller", p.New, c.Kind, c.Name)
			}
			if c.Change != "removed" && !c.Minimal {
				t.Errorf("%s: %s %s %s alone passes the minimal caller", p.New, c.Kind, c.Name, c.Change)
			}
		}
		if lost {
			n.lost++
		}
		if d.Class == iac.InterfaceUnknown {
			n.unknown++
		}
		if d.Class == iac.InterfaceCompatible {
			n.compatible++
		}
		if d.Class == iac.InterfaceCompatible && (p.Full || p.Minimal) {
			t.Errorf("%s: compatible, but full fails %v and minimal fails %v", p.New, p.Full, p.Minimal)
		}
		if len(d.BasePartial)+len(d.Partial) > 0 {
			n.partial++
			continue
		}
		for _, c := range d.Changes {
			if c.Class == iac.InterfaceBreaking {
				got = append(got, c.Kind+" "+c.Name+" "+c.Change)
			}
		}
		slices.Sort(want)
		slices.Sort(got)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: breaking %q, oracle %q", p.New, got, want)
		}
	}
	t.Logf("changed pairs %d fail %d pass %d lost default %d unknown %d partial %d compatible %d", n.changed, n.fail, n.pass, n.lost, n.unknown, n.partial, n.compatible)
	return n
}

// LP2-67b: the answers of terraform validate were written by calibration/oracles/lang-library/lp2-67b. The pairs of
// testdata/interfacediff are written by hand and always run. The release pairs of the bar are third-party files, so
// they run when FATHOM_LP2_67B_CORPUS names the folder the oracle fetched and graded.
func TestInterfaceChangeAgreesWithTerraformValidate(t *testing.T) {
	const hand = "testdata/interfacediff"
	if n := gradePairs(t, hand, filepath.Join(hand, "terraform.json")); n.fail < 5 || n.pass < 4 || n.lost < 2 {
		t.Errorf("hand-written pairs under their floor: %+v", n)
	}
	corpus := os.Getenv("FATHOM_LP2_67B_CORPUS")
	if corpus == "" {
		t.Log("release pairs not run: FATHOM_LP2_67B_CORPUS is unset")
		return
	}
	n := gradePairs(t, corpus, filepath.Join(corpus, "terraform.json"))
	if n.changed < 150 || n.fail < 40 || n.pass < 40 || n.lost < 10 {
		t.Errorf("sample under the bar: %+v", n)
	}
	if n.unknown*10 > n.pairs*4 {
		t.Errorf("%d of %d pairs unknown, over 0.40", n.unknown, n.pairs)
	}
}
