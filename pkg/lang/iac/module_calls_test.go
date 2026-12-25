package iac_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

type callCase struct {
	name       string
	caller     string // folder of the calling root module
	old, after map[string]string
	fault      bool
}

// callCases builds, for every layout and call form, nine changes that break the call and nine that leave it sound.
func callCases() []callCase {
	layouts := []struct{ caller, module, source string }{
		{".", "mod", "./mod"},
		{".", "modules/a", "./modules/a"},
		{"stacks/x", "modules/a", "../../modules/a"},
	}
	forms := []struct{ name, meta, ref string }{
		{"plain", "", "module.m.out"},
		{"count", "  count = 1\n", "module.m[0].out"},
		{"each", "  for_each = toset([\"k\"])\n", "module.m[\"k\"].out"},
	}
	const variables = "variable \"a\" {}\nvariable \"opt\" {\n  default = \"x\"\n}\n"
	const outputs = "output \"out\" {\n  value = var.a\n}\noutput \"extra\" {\n  value = var.opt\n}\n"
	type change struct {
		name, args, reads, vars, outs string
		fault                         bool
	}
	out := func(value string) string { return "output \"r\" {\n  value = " + value + "\n}\n" }
	var cases []callCase
	for li, l := range layouts {
		for _, f := range forms {
			read := out(f.ref)
			gone := strings.Replace(outputs, "output \"out\"", "output \"new\"", 1)
			star := map[string]string{"plain": "module.m.out", "count": "module.m[*].out", "each": "module.m[\"k\"].out"}[f.name]
			legacy := map[string]string{"plain": "\"v-${module.m.out}\"", "count": "module.m.*.out", "each": "\"v-${module.m[\"k\"].out}\""}[f.name]
			dynamic := map[string]string{"plain": "module.m.out", "count": "module.m[length([])].out", "each": "module.m[lower(\"K\")].out"}[f.name]
			changes := []change{
				{name: "removed-variable", args: "  a = \"1\"\n  opt = \"2\"\n", reads: read, vars: "variable \"a\" {}\n", outs: strings.Replace(outputs, "var.opt", "var.a", 1), fault: true},
				{name: "new-required", args: "  a = \"1\"\n", reads: read, vars: variables + "variable \"b\" {}\n", outs: outputs, fault: true},
				{name: "default-removed", args: "  a = \"1\"\n", reads: read, vars: "variable \"a\" {}\nvariable \"opt\" {}\n", outs: outputs, fault: true},
				{name: "renamed-variable", args: "  a = \"1\"\n", reads: read, vars: strings.Replace(variables, "\"a\"", "\"z\"", 1), outs: strings.Replace(outputs, "var.a", "var.z", 1), fault: true},
				{name: "removed-output", args: "  a = \"1\"\n", reads: read, vars: variables, outs: gone, fault: true},
				{name: "removed-output-local", args: "  a = \"1\"\n", reads: "locals {\n  r = [" + f.ref + "]\n}\n" + out("local.r"), vars: variables, outs: gone, fault: true},
				{name: "removed-output-splat", args: "  a = \"1\"\n", reads: out(star), vars: variables, outs: gone, fault: true},
				{name: "removed-output-template", args: "  a = \"1\"\n", reads: out(legacy), vars: variables, outs: gone, fault: true},
				{name: "removed-output-dynamic", args: "  a = \"1\"\n", reads: out(dynamic), vars: variables, outs: gone, fault: true},

				{name: "unchanged", args: "  a = \"1\"\n", reads: read, vars: variables, outs: outputs},
				{name: "optional-added", args: "  a = \"1\"\n", reads: read, vars: variables + "variable \"b\" {\n  default = null\n}\n", outs: outputs},
				{name: "output-added", args: "  a = \"1\"\n", reads: out(star), vars: variables, outs: outputs + "output \"more\" {\n  value = 1\n}\n"},
				{name: "unpassed-removed", args: "  a = \"1\"\n", reads: out(legacy), vars: "variable \"a\" {}\n", outs: strings.Replace(outputs, "var.opt", "var.a", 1)},
				{name: "unread-removed", args: "  a = \"1\"\n", reads: out(dynamic), vars: variables, outs: "output \"out\" {\n  value = var.a\n}\n"},
				{name: "required-passed", args: "  a = \"1\"\n  b = \"2\"\n", reads: read, vars: variables + "variable \"b\" {}\n", outs: outputs},
				{name: "depends-on", args: "  a = \"1\"\n  depends_on = [terraform_data.d]\n", reads: read + "resource \"terraform_data\" \"d\" {}\n", vars: variables, outs: outputs},
				{name: "after-module", args: "  a = \"1\"\n", reads: read + "resource \"terraform_data\" \"d\" {\n  depends_on = [module.m]\n}\n", vars: variables, outs: gone + "output \"out\" {\n  value = 1\n}\n"},
				{name: "moved", args: "  a = \"1\"\n", reads: read + "moved {\n  from = module.gone.terraform_data.x\n  to   = module.m.terraform_data.x\n}\n", vars: variables, outs: outputs},
			}
			for _, c := range changes {
				main := func(args string) string {
					return "module \"m\" {\n  source = \"" + l.source + "\"\n" + f.meta + args + "}\n"
				}
				args := c.args
				if f.name == "count" && c.name == "moved" {
					c.reads = out(f.ref)
				}
				tree := func(vars, outs string) map[string]string {
					return map[string]string{
						path.Join(l.caller, "main.tf"):    main(args),
						path.Join(l.caller, "outputs.tf"): c.reads,
						l.module + "/variables.tf":        vars,
						l.module + "/outputs.tf":          outs,
					}
				}
				oldArgs := strings.Replace(args, "  b = \"2\"\n", "", 1)
				old := tree(variables, outputs)
				old[path.Join(l.caller, "main.tf")] = main(oldArgs)
				cases = append(cases, callCase{
					name: fmt.Sprintf("%d-%s-%s", li, f.name, c.name), caller: l.caller, old: old,
					after: tree(c.vars, c.outs), fault: c.fault,
				})
			}
		}
	}
	return cases
}

func mapFS(files map[string]string) fstest.MapFS {
	got := fstest.MapFS{}
	for name, text := range files {
		got[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return got
}

func readCalls(old, after map[string]string) iac.ModuleCallReport {
	var was fs.FS = mapFS(old)
	return iac.ReadModuleCallMisfits(context.Background(), was, mapFS(after), iac.ModuleCallLimits{})
}

// tofuValid runs tofu init and validate on one tree.
func tofuValid(t *testing.T, tofu string, c callCase) bool {
	t.Helper()
	root := t.TempDir()
	for name, text := range c.after {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-backend=false", "-no-color"}, {"validate", "-no-color"}} {
		cmd := exec.Command(tofu, args...)
		cmd.Dir = filepath.Join(root, filepath.FromSlash(c.caller))
		if out, err := cmd.CombinedOutput(); err != nil {
			if _, ok := err.(*exec.ExitError); !ok {
				t.Fatalf("%s: %v: %s", c.name, err, out)
			}
			return false
		}
	}
	return true
}

// LP2-236: testdata/modulecalls/tofu.json holds what tofu validate said of the NEW tree of every case. Set
// FATHOM_LP2_236_TOFU to a tofu binary to ask it again.
func TestTerraformCallMisfits(t *testing.T) {
	raw, err := os.ReadFile("testdata/modulecalls/tofu.json")
	if err != nil {
		t.Fatal(err)
	}
	var answers struct {
		Invalid []string `json:"invalid"`
		Cases   int      `json:"cases"`
	}
	if err := json.Unmarshal(raw, &answers); err != nil {
		t.Fatal(err)
	}
	cases := callCases()
	if answers.Cases != len(cases) {
		t.Fatalf("tofu answered %d cases, there are %d", answers.Cases, len(cases))
	}
	tofu := os.Getenv("FATHOM_LP2_236_TOFU")
	faults, sound := 0, 0
	for _, c := range cases {
		invalid := slices.Contains(answers.Invalid, c.name)
		if tofu != "" && tofuValid(t, tofu, c) == invalid {
			t.Errorf("%s: tofu validate disagrees with the stored answer", c.name)
		}
		if invalid != c.fault {
			t.Errorf("%s: tofu invalid %v, seeded %v", c.name, invalid, c.fault)
		}
		got := readCalls(c.old, c.after)
		if (len(got.Rows) > 0) != invalid {
			t.Errorf("%s: rows %+v, tofu invalid %v", c.name, got.Rows, invalid)
		}
		if !got.Complete || len(got.Unknown) > 0 || got.FilesRead != 8 {
			t.Errorf("%s: %+v", c.name, got)
		}
		if c.fault {
			faults++
		} else {
			sound++
		}
	}
	if faults < 40 || sound < 40 {
		t.Errorf("%d faults and %d sound calls", faults, sound)
	}
	t.Run("rows", testCallRows)
	t.Run("unknown", testCallUnknown)
}

func testCallRows(t *testing.T) {
	old := map[string]string{
		"main.tf":  "module \"m\" {\n  source = \"./mod\"\n  stale = 1\n}\noutput \"r\" {\n  value = module.m.out\n}\n",
		"mod/a.tf": "output \"out\" {\n  value = 1\n}\n",
	}
	after := maps.Clone(old)
	after["main.tf"] = "\n\n" + strings.Replace(old["main.tf"], "stale = 1\n", "stale = 1\n  fresh = 2\n", 1)
	after["mod/a.tf"] = "variable \"b\" {}\n"
	want := []iac.ModuleCallMisfit{
		{Path: "main.tf", Line: 3, Module: "m", Class: iac.CallMissingInput, Name: "b"},
		{Path: "main.tf", Line: 6, Module: "m", Class: iac.CallUnknownArgument, Name: "fresh"},
		{Path: "main.tf", Line: 9, Module: "m", Class: iac.CallMissingOutput, Name: "out"},
	}
	// The unknown argument was there before, on another line.
	if got := readCalls(old, after); !reflect.DeepEqual(got.Rows, want) || !got.Complete {
		t.Errorf("rows %+v", got)
	}
}

func testCallUnknown(t *testing.T) {
	const call = "module \"m\" {\n  source = \"./mod\"\n  gone = 1\n}\n"
	const variable = "variable \"gone\" {\n  default = 1\n}\n"
	for name, tc := range map[string]struct {
		add      map[string]string
		reason   string
		complete bool
	}{
		"remote":          {map[string]string{"main.tf": "module \"m\" {\n  source = \"example/x/y\"\n  gone = 1\n}\n"}, iac.CallRemoteSource, true},
		"computed":        {map[string]string{"main.tf": "module \"m\" {\n  source = \"./${var.x}\"\n  gone = 1\n}\n"}, iac.CallComputedSource, true},
		"outside":         {map[string]string{"main.tf": "module \"m\" {\n  source = \"../mod\"\n  gone = 1\n}\n"}, iac.CallOutsideTree, true},
		"no folder":       {map[string]string{"main.tf": "module \"m\" {\n  source = \"./none\"\n  gone = 1\n}\n"}, iac.CallNoModule, true},
		"callee override": {map[string]string{"mod/override.tf": variable}, iac.GapOverrideFile, true},
		"callee json":     {map[string]string{"mod/x.tf.json": "{}"}, iac.GapJSONFile, true},
		"callee syntax":   {map[string]string{"mod/x.tf": "locals {"}, iac.GapSyntaxError, false},
		"caller override": {map[string]string{"override.tf": variable}, iac.GapOverrideFile, true},
		"caller json":     {map[string]string{"x.tf.json": "{}"}, iac.GapJSONFile, true},
		"caller syntax":   {map[string]string{"x.tf": "locals {"}, iac.GapSyntaxError, false},
	} {
		old := map[string]string{"main.tf": call, "mod/a.tf": variable}
		after := map[string]string{"main.tf": call, "mod/a.tf": ""}
		maps.Copy(after, tc.add)
		got := readCalls(old, after)
		if len(got.Rows) != 0 || got.Complete != tc.complete || !slices.ContainsFunc(got.Unknown, func(u iac.ModuleCallUnknown) bool { return u.Reason == tc.reason }) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	old := map[string]string{
		"main.tf":  "module \"m\" {\n  source = \"./mod\"\n}\noutput \"r\" {\n  value = { for k, v in module.m : k => v }\n}\n",
		"mod/a.tf": "output \"out\" {\n  value = 1\n}\n",
	}
	after := maps.Clone(old)
	after["mod/a.tf"] = ""
	if got := readCalls(old, after); len(got.Rows) != 0 || len(got.Unknown) != 1 || got.Unknown[0].Reason != iac.CallWholeModuleRead {
		t.Errorf("whole read: %+v", got)
	}
	// A misfit is not called new where the old call was not judged.
	old = map[string]string{"main.tf": "module \"m\" {\n  source = \"example/x/y\"\n  gone = 1\n}\n", "mod/a.tf": ""}
	after = map[string]string{"main.tf": call, "mod/a.tf": ""}
	if got := readCalls(old, after); len(got.Rows) != 0 || len(got.Unknown) != 1 || got.Unknown[0].Reason != iac.CallOldNotRead {
		t.Errorf("old remote: %+v", got)
	}
	limited := iac.ReadModuleCallMisfits(context.Background(), mapFS(old), mapFS(after), iac.ModuleCallLimits{MaxFiles: 1})
	if limited.Complete || len(limited.Rows) != 0 || len(limited.Skipped) == 0 {
		t.Errorf("file limit: %+v", limited)
	}
}
