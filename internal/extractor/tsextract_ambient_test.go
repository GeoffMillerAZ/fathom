package extractor

import "testing"

func TestTypeScriptAmbientVariablesUseExistingKinds(t *testing.T) {
	e, err := NewTSExtractor("typescript")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	src := `declare const AmbientConst: string;
declare let AmbientLet: number;
declare var AmbientVar: boolean;
export declare const ExportedAmbient: string;
declare const { DestructuredAmbient }: { DestructuredAmbient: string };
declare namespace AmbientSpace { const NestedAmbient: number; }
const PlainConst = 1;
let PlainLet = 2;
var PlainVar = 3;
`
	nodes, err := e.Extract("svc", "src/ambient.ts", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"AmbientConst":    1,
		"AmbientLet":      2,
		"AmbientVar":      3,
		"ExportedAmbient": 4,
		"PlainConst":      7,
		"PlainLet":        8,
		"PlainVar":        9,
	}
	got := make(map[string]int)
	for _, node := range nodes {
		if _, ok := want[node.Name]; ok {
			if node.Kind != "JSConst" {
				t.Errorf("%s kind = %q, want JSConst", node.Name, node.Kind)
			}
			got[node.Name] = node.Line
		}
		if node.Name == "DestructuredAmbient" || node.Name == "AmbientSpace" || node.Name == "NestedAmbient" {
			t.Errorf("%s unexpectedly emitted", node.Name)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("relevant symbols = %v, want exactly %v", got, want)
	}
	for name, line := range want {
		if got[name] != line {
			t.Errorf("%s line = %d, want %d", name, got[name], line)
		}
	}
}
