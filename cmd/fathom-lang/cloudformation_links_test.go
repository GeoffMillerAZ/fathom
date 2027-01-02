package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestCloudFormationTemplateLocations(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.json":  `{"Resources":{"Child":{"Type":"AWS::CloudFormation::Stack","Properties":{"TemplateURL":"child.yaml"}},"App":{"Type":"AWS::Serverless::Application","Properties":{"Location":"https://withheld.invalid/app.yaml"}}}}`,
		"child.yaml": "Resources:\n  Bucket:\n    Type: AWS::S3::Bucket\n",
	})
	for _, verb := range []string{"links", "inventory"} {
		args := []string{verb, "-root", root}
		if verb == "links" {
			args = append(args, "-family", "cloudformation")
		}
		out, stderr, code := runGraph(t, args...)
		if code != 0 || strings.Contains(out+stderr, "withheld.invalid") {
			t.Fatalf("%s exit %d or location exposed", verb, code)
		}
		var got struct {
			Links  []view.Link
			Inputs []view.InventoryEntry
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		if verb == "links" {
			if len(got.Links) != 2 {
				t.Errorf("links: %+v", got.Links)
			}
		} else {
			if len(got.Inputs) != 1 || got.Inputs[0].PinClass != "unpinned" || got.Inputs[0].Reference != "" {
				t.Fatalf("inventory: %+v", got.Inputs)
			}
			requireInventorySource(t, root, got.Inputs)
		}
		schema, _, code := runCmd(t, "schema", verb)
		if code != 0 {
			t.Fatalf("schema %s exit %d", verb, code)
		}
		if err := schemaChecker(t, verb, []byte(schema))([]byte(out)); err != nil {
			t.Errorf("%s: %v", verb, err)
		}
	}
}
