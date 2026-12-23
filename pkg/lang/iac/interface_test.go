package iac_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func mapModule(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for n, s := range files {
		m[n] = &fstest.MapFile{Data: []byte(s)}
	}
	return m
}

func TestReadModuleInterfaceReadsInputsAndOutputs(t *testing.T) {
	fsys := mapModule(map[string]string{
		"m/variables.tf": `variable "b" {
  type      = map(object({ x = optional(string) }))
  default   = null
  sensitive = "true"
  nullable  = false
}
variable "a" {}
variable "c" {
  type      = "list"
  sensitive = var.z
  nullable  = !true
}
`,
		"m/main.tf":    "output \"o\" {\n  value     = 1\n  sensitive = true\n}\n",
		"m/x.tf":       "variable \"shadowed\" {}\n",
		"m/x.tofu":     "variable \"d\" {\n  type = any\n}\n",
		"m/.dot.tf":    "variable \"dot\" {}\n",
		"m/child/c.tf": "variable \"child\" {}\n",
	})
	got, err := iac.ReadModuleInterface(context.Background(), fsys, "m")
	if err != nil {
		t.Fatal(err)
	}
	want := &iac.ModuleInterface{
		Inputs: []iac.ModuleInput{
			{Name: "a", Path: "m/variables.tf", Line: 7, Type: "unset", Required: true, Sensitive: "false", Nullable: "true"},
			{Name: "b", Path: "m/variables.tf", Line: 1, Type: "map", Sensitive: "true", Nullable: "false"},
			{Name: "c", Path: "m/variables.tf", Line: 8, Type: "list", Required: true, Sensitive: "unknown", Nullable: "unknown"},
			{Name: "d", Path: "m/x.tofu", Line: 1, Type: "any", Required: true, Sensitive: "false", Nullable: "true"},
		},
		Outputs: []iac.ModuleOutput{{Name: "o", Path: "m/main.tf", Line: 1, Sensitive: "true"}},
		Partial: []iac.InterfaceGap{},
	}
	// JSON holds the exported fields, which are the answer: what the reader keeps to compare versions is not.
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestReadModuleInterfaceNamesWhatMakesItPartial(t *testing.T) {
	fsys := mapModule(map[string]string{
		"a.tf":            "variable \"a\" {}\nvariable \"a\" {}\nvariable {}\n",
		"bad.tf":          "variable \"b\" {}\nresource {{{\n",
		"override.tf":     "variable \"o\" {}\n",
		"x_override.tf":   "variable \"p\" {}\n",
		"j.tf.json":       "{}",
		"k_override.tofu": "",
	})
	got, err := iac.ReadModuleInterface(context.Background(), fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	want := []iac.InterfaceGap{
		{Path: "a.tf", Reason: iac.GapDuplicateName}, {Path: "a.tf", Reason: iac.GapMalformedBlock},
		{Path: "bad.tf", Reason: iac.GapSyntaxError}, {Path: "j.tf.json", Reason: iac.GapJSONFile},
		{Path: "k_override.tofu", Reason: iac.GapOverrideFile}, {Path: "override.tf", Reason: iac.GapOverrideFile},
		{Path: "x_override.tf", Reason: iac.GapOverrideFile},
	}
	if !reflect.DeepEqual(got.Partial, want) {
		t.Errorf("partial %+v", got.Partial)
	}
	var names []string
	for _, in := range got.Inputs {
		names = append(names, in.Name)
	}
	if !reflect.DeepEqual(names, []string{"a", "b"}) {
		t.Errorf("inputs %v", names)
	}
}

func TestReadModuleInterfaceRefuses(t *testing.T) {
	fsys := mapModule(map[string]string{"d/README.md": "x"})
	if _, err := iac.ReadModuleInterface(context.Background(), fsys, "d"); !errors.Is(err, iac.ErrNoModule) {
		t.Errorf("no .tf file: %v", err)
	}
	big := fstest.MapFS{"a.tf": {Data: make([]byte, iac.MaxFileBytes+1)}}
	if _, err := iac.ReadModuleInterface(context.Background(), big, "."); !errors.Is(err, iac.ErrLimit) {
		t.Errorf("big file: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := iac.ReadModuleInterface(ctx, fsys, "d"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}
