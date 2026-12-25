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
declare const MultiFirst: string, MultiSecond: any;
declare const { DestructuredAmbient }: { DestructuredAmbient: string };
declare namespace AmbientSpace { export declare const NestedExportedAmbient: number; const NestedAmbient: number; }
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
		"MultiFirst":      5,
		"MultiSecond":     5,

		"DestructuredAmbient": 6,
		"PlainConst":          8,
		"PlainLet":            9,
		"PlainVar":            10,
	}
	ambientOrdinary := map[string]string{
		"AmbientConst":    "PlainConst",
		"AmbientLet":      "PlainLet",
		"AmbientVar":      "PlainVar",
		"ExportedAmbient": "PlainConst",
		"MultiFirst":      "PlainConst",
		"MultiSecond":     "PlainConst",

		"DestructuredAmbient": "PlainConst",
	}
	got := make(map[string]int)
	kinds := make(map[string]string)
	for _, node := range nodes {
		if _, ok := want[node.Name]; ok {
			got[node.Name] = node.Line
			kinds[node.Name] = string(node.Kind)
		}
		if node.Name == "AmbientSpace" || node.Name == "NestedAmbient" || node.Name == "NestedExportedAmbient" {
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
	for ambient, ordinary := range ambientOrdinary {
		if kinds[ambient] != kinds[ordinary] {
			t.Errorf("%s kind = %q, ordinary %s kind = %q", ambient, kinds[ambient], ordinary, kinds[ordinary])
		}
	}
}
