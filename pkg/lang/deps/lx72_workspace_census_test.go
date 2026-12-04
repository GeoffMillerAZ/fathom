package deps_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type lx72ImportSite struct {
	File     string
	Line     int
	Operand  string
	Target   string
	Complete bool
}

func TestLX72WorkspaceImportSites(t *testing.T) {
	if os.Getenv("FATHOM_LX72_CENSUS") != "1" {
		t.Skip("opt-in LX-72 workspace import census")
	}

	root := requiredPythonEnv(t, "FATHOM_GOD5_ROOT")
	output := requiredPythonEnv(t, "FATHOM_LX72_OUTPUT")
	pins := god5SpentPins(t)
	for _, pin := range pins {
		if pin.Subject != "etcd" {
			continue
		}
		subject, primary := god5Subject(t, root, pin)
		tree, selected := covFreeze(t, subject, primary)
		inputs := make([]deps.Input, len(selected))
		for i, name := range selected {
			inputs[i] = deps.Input{Path: name, Dialect: "go"}
		}
		files, err := deps.ReadGOD5Harness(t.Context(), covView(tree), inputs)
		if err != nil || len(files) != len(selected) {
			t.Fatal("F76 workspace model could not reproduce the LX-72 input")
		}
		var sites []lx72ImportSite
		for i, file := range files {
			start := len(sites)
			for _, edge := range file.Modeled.Edges {
				if edge.Kind != deps.KindImport || edge.Provenance != deps.ProvenanceExtension {
					continue
				}
				if edge.Resolution != deps.ResolvedDirectory || edge.Line <= 0 {
					t.Fatal("modeled workspace import lacks directory or source-line evidence")
				}
				sites = append(sites, lx72ImportSite{
					File: selected[i], Line: edge.Line, Operand: edge.Raw,
					Target: edge.To, Complete: file.Modeled.Complete,
				})
			}
			if len(sites)-start != file.Bindings {
				t.Fatal("modeled import projection disagrees with the F76 count")
			}
		}
		if after, _ := covFreeze(t, subject, primary); !reflect.DeepEqual(tree, after) {
			t.Fatal("tracked workspace input changed during the observation")
		}
		covWrite(t, filepath.Join(output, "sites.json"), asJSON(t, sites))
		t.Logf("exported %d modeled workspace import sites from %d pinned Go files", len(sites), len(selected))
		return
	}
	t.Fatal("workspace census subject is absent from the pins")
}

// TestLX72WorkspaceReaderReplay records complete per-file SDK output in a
// private campaign. Run the same test against the before and after readers.
func TestLX72WorkspaceReaderReplay(t *testing.T) {
	if os.Getenv("FATHOM_LX72_REPLAY") != "1" {
		t.Skip("opt-in LX-72 SDK output replay")
	}

	root := requiredPythonEnv(t, "FATHOM_GOD5_ROOT")
	output := requiredPythonEnv(t, "FATHOM_LX72_OUTPUT")
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, pin := range append(covGoPins(t), god5SpentPins(t)...) {
		subject, primary := god5Subject(t, root, pin)
		tree, selected := covFreeze(t, subject, primary)
		view := covView(tree)
		results := make([]deps.FileDeps, 0, len(selected))
		for _, name := range selected {
			file, err := reader.ReadFile(t.Context(), view, deps.Input{Path: name, Dialect: "go"}, tree[name].Data)
			if err != nil {
				t.Fatalf("%s SDK replay failed: %v", pin.Subject, err)
			}
			results = append(results, file)
		}
		if after, _ := covFreeze(t, subject, primary); !reflect.DeepEqual(tree, after) {
			t.Fatal("tracked workspace input changed during SDK replay")
		}
		covWrite(t, filepath.Join(output, pin.Subject+".json"), asJSON(t, results))
		t.Logf("recorded %d complete SDK output records for %s", len(results), pin.Subject)
	}
}
