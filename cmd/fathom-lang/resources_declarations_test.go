package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLX25FactsOnlyResources(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.tofu", `variable "example" {
  default = "declaration-value-marker"
}
resource "native_fixture" "sample" {
  attr = "resource-value-marker"
}
`)
	write(t, root, "call.tf", `module "child" { source = "./child" }`)
	write(t, root, "child/main.tf", "locals { child = 1 }")

	baseline, stderr, code := runCmd(t, "resources", "-root", root, "main.tofu")
	if code != 0 || strings.Contains(baseline, "declarations") {
		t.Fatalf("incumbent resource form changed, exit %d: %s%s", code, stderr, baseline)
	}
	for _, target := range [][]string{{"main.tofu"}, {"-module", "."}} {
		args := append([]string{"resources", "-root", root, "-declarations"}, target...)
		out, stderr, code := runCmd(t, args...)
		if code != 0 {
			t.Fatalf("declaration read exit %d: %s", code, stderr)
		}
		inProcess, stderr, code := runCmd(t, append([]string{"resources", "-in-process"}, args[1:]...)...)
		if code != 0 || inProcess != out {
			t.Fatalf("supervised and in-process facts differ, exit %d: %s", code, stderr)
		}
		var report struct{ Files []resourceResult }
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		if len(report.Files) != 1 || report.Files[0].Result == nil {
			t.Fatalf("missing successful read: %s", out)
		}
		facts := report.Files[0].Result.Declarations
		if len(facts) != 1 || facts[0].Kind != "variable" || facts[0].Name != "example" {
			t.Fatalf("missing declaration evidence: %s", out)
		}
		for _, suppressed := range []string{"declaration-value-marker", "resource-value-marker", "./child", "\"links\""} {
			if strings.Contains(out, suppressed) {
				t.Errorf("facts emitted %q", suppressed)
			}
		}
	}
	out, _, code := runCmd(t, "resources", "-root", root, "-declarations", "-values", "main.tofu")
	if code != 2 || out != "" {
		t.Fatalf("facts with values exit %d: %s", code, out)
	}
	out, stderr, code = runCmd(t, "links", "-root", root)
	if code != 0 || strings.Contains(out, "\"relation\":\"module") {
		t.Fatalf("links acquired a module relation or failed, exit %d: %s%s", code, stderr, out)
	}
}
