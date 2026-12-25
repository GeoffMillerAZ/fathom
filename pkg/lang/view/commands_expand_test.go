package view_test

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestCommandsMakeExpandsLiteralVariables(t *testing.T) {
	checkCommands(t, map[string]string{
		"Makefile": "D := out\nB = $(D)/bin\nL ::= one two\nexport E = e\nE2 =\n" +
			"include v.mk\n.PHONY: ${L} $(E)\n$(B) $(I): x\n$(E2):\n",
		"v.mk": "I = inc\n",
	}, []string{
		"Makefile e Makefile:7 . phony true",
		"Makefile inc Makefile:8 . file true",
		"Makefile one Makefile:7 . phony true",
		"Makefile out/bin Makefile:8 . file true",
		"Makefile two Makefile:7 . phony true",
	}, nil)
}

// make drops a leading "./" from a .PHONY word as from a target.
func TestCommandsMakeExpandedDotSlash(t *testing.T) {
	checkCommands(t, map[string]string{
		"Makefile": "B = ./bin\n.PHONY: $(B).sum\n$(B).sum:\n",
	}, []string{"Makefile bin.sum Makefile:2 . phony true"}, nil)
}

// Each of these could name something else, so the name stays unknown.
func TestCommandsMakeKeepsDoubtfulVariablesUnknown(t *testing.T) {
	for name, head := range map[string]string{
		"conditional-default":  "V ?= a\n",
		"append":               "V = a\nV += b\n",
		"shell":                "V != echo a\n",
		"twice":                "V = a\nV = b\n",
		"override":             "override V = a\n",
		"unexport-twice":       "V = a\nunexport V = b\n",
		"in-condition":         "ifdef X\nV = a\nendif\n",
		"undefined":            "",
		"function":             "V = $(subst a,b,a)\n",
		"curdir":               "V = $(CURDIR)/a\n",
		"makefile-list":        "V = $(MAKEFILE_LIST)\n",
		"cycle":                "V = $(V)\n",
		"early-reference":      "V := $(W)\nW = a\n",
		"define":               "define V\na\nendef\n",
		"undefine":             "V = a\nundefine V\n",
		"computed-name":        "V = a\nN = V\n$(N) = b\n",
		"computed-name-spaced": "V = a\n$(addprefix ,V) = b\n",
		"computed-name-simple": "V = a\nexport $(addprefix ,V) := b\n",
		"computed-name-export": "V = a\nexport $(addprefix ,V) = b\n",
		"computed-name-suffix": "V = a\nA_$(addprefix ,V) = b\n",
		"unread-include":       "V = a\n-include no.mk\n",
		"conditional-include":  "V = a\nifdef X\ninclude v.mk\nendif\n",
		"generated-rules":      "V = a\n$(call f)\n",
		"recipe-prefix":        "V = a\n.RECIPEPREFIX = >\n",
		"eval-in-define":       "V = a\ndefine f\n$(eval V = b)\nendef\nX := $(call f)\n",
	} {
		t.Run(name, func(t *testing.T) {
			report := view.ReadCommands(context.Background(), commandTree(map[string]string{"Makefile": head + "$(V):\n", "v.mk": "X = a\n"}), view.TreeOptions{})
			for _, c := range report.Commands {
				if c.Name != "" || c.NameUnknown != "variable" {
					t.Errorf("name %q, unknown %q", c.Name, c.NameUnknown)
				}
			}
			if len(report.Commands) != 1 || report.Files[0].Status != view.CommandFilePartial {
				t.Errorf("%d commands, status %s", len(report.Commands), report.Files[0].Status)
			}
		})
	}
}

func TestCommandsMarkVendoredFiles(t *testing.T) {
	report := view.ReadCommands(context.Background(), commandTree(map[string]string{
		"Makefile": "a:\n", "vendor/x/y/Makefile": "b:\n", "vendored/Makefile": "c:\n",
	}), view.TreeOptions{})
	for _, file := range report.Files {
		if want := file.Path == "vendor/x/y/Makefile"; file.Vendored != want {
			t.Errorf("%s vendored %v", file.Path, file.Vendored)
		}
	}
	if len(report.Files) != 3 || len(report.Commands) != 3 {
		t.Errorf("%d files, %d commands", len(report.Files), len(report.Commands))
	}
}
