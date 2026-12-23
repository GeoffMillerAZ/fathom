package iac_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

type inspectInput struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Required  bool   `json:"required"`
	Sensitive bool   `json:"sensitive"`
}

type inspectOutput struct {
	Name      string `json:"name"`
	Sensitive bool   `json:"sensitive"`
}

// LP2-67a: over the pinned modules of testdata/interface the reader and terraform-config-inspect, whose answers
// calibration/oracles/lang-library/lp2-67a wrote, agree in both directions in every module not marked partial.
func TestModuleInterfaceAgreesWithConfigInspect(t *testing.T) {
	raw, err := os.ReadFile("testdata/interface/config-inspect.json")
	if err != nil {
		t.Fatal(err)
	}
	var modules []struct {
		Dir     string          `json:"dir"`
		Inputs  []inspectInput  `json:"inputs"`
		Outputs []inspectOutput `json:"outputs"`
	}
	if err := json.Unmarshal(raw, &modules); err != nil {
		t.Fatal(err)
	}
	fsys := os.DirFS("testdata/interface")
	var partial, inputs, required, sensitive, outputs, sensitiveOutputs int
	for _, m := range modules {
		got, err := iac.ReadModuleInterface(context.Background(), fsys, m.Dir)
		if err != nil {
			t.Fatalf("%s: %v", m.Dir, err)
		}
		if len(got.Partial) > 0 {
			partial++
			continue
		}
		ins, outs := []inspectInput{}, []inspectOutput{}
		for _, in := range got.Inputs {
			if in.Sensitive == iac.FlagUnknown {
				t.Errorf("%s: input %s: sensitive unknown", m.Dir, in.Name)
			}
			ins = append(ins, inspectInput{in.Name, in.Type, in.Required, in.Sensitive == iac.FlagTrue})
			inputs++
			if in.Required {
				required++
			}
			if in.Sensitive == iac.FlagTrue {
				sensitive++
			}
		}
		for _, out := range got.Outputs {
			if out.Sensitive == iac.FlagUnknown {
				t.Errorf("%s: output %s: sensitive unknown", m.Dir, out.Name)
			}
			outs = append(outs, inspectOutput{out.Name, out.Sensitive == iac.FlagTrue})
			outputs++
			if out.Sensitive == iac.FlagTrue {
				sensitiveOutputs++
			}
		}
		if !reflect.DeepEqual(ins, m.Inputs) {
			t.Errorf("%s: inputs\n got %+v\nwant %+v", m.Dir, ins, m.Inputs)
		}
		if !reflect.DeepEqual(outs, m.Outputs) {
			t.Errorf("%s: outputs\n got %+v\nwant %+v", m.Dir, outs, m.Outputs)
		}
	}
	t.Logf("modules %d partial %d inputs %d required %d sensitive %d outputs %d sensitive %d",
		len(modules), partial, inputs, required, sensitive, outputs, sensitiveOutputs)
	if len(modules) < 60 || inputs < 600 || required < 200 || sensitive < 30 || outputs < 200 {
		t.Errorf("population under the bar")
	}
	if partial*10 > len(modules) {
		t.Errorf("%d of %d modules partial, over 0.10", partial, len(modules))
	}
}
