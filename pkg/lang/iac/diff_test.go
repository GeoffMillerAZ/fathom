package iac_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func TestDiffResourcesReportsClassTransitionsAndUnknownValues(t *testing.T) {
	before := readDiffFile(t, "module/main.tf", `
resource "widget_thing" "shared" {
  name = "example"
  retained = "no value requested"
}
resource "widget_thing" "removed" {}
`)
	after := readDiffFile(t, "module/new.tf", `
resource "widget_thing" "shared" {
  name = var.name
  retained = "no value requested"
  added = true
}
resource "widget_thing" "added" {}
`)
	got := iac.DiffResources(before, after)
	if got.Incomplete || len(got.Changes) != 3 {
		t.Fatalf("change set: %+v", got)
	}
	for i, status := range []string{"added", "removed", "changed"} {
		if got.Changes[i].Status != status || got.Changes[i].Address.Scope != "module" {
			t.Errorf("change %d = %+v, want %s", i, got.Changes[i], status)
		}
	}
	want := []iac.AttributeChange{
		{Path: "added", Status: "added", Before: []iac.Class{}, After: []iac.Class{iac.ClassLiteral}},
		{Path: "name", Status: "changed", Before: []iac.Class{iac.ClassLiteral}, After: []iac.Class{iac.ClassReference}},
		{Path: "retained", Status: "unknown", Reason: "value-not-comparable", Before: []iac.Class{iac.ClassLiteral}, After: []iac.Class{iac.ClassLiteral}},
	}
	if !reflect.DeepEqual(got.Changes[2].Attrs, want) {
		t.Fatalf("attribute transitions: %+v, want %+v", got.Changes[2].Attrs, want)
	}
	golden, err := os.ReadFile("testdata/resource-changes.json")
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, golden); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(got)
	if err != nil || !bytes.Equal(wire, compact.Bytes()) {
		t.Fatalf("change set JSON: %s (%v), want %s", wire, err, compact.Bytes())
	}
}

func TestDiffResourcesUsesCloudFormationComparison(t *testing.T) {
	const name = "template.yaml"
	const before = `Resources:
  Example:
    Type: AWS::Example::Thing
    Properties:
      Enabled: true
      Title: résumé
`
	const after = `Resources:
  Example:
    Type: AWS::Example::Thing
    Properties:
      Enabled: false
      Title: "résumé"
`
	got := iac.DiffResources(readDiffFile(t, name, before), readDiffFile(t, name, after), iac.ResourceSources{
		Before: map[string][]byte{name: []byte(before)}, After: map[string][]byte{name: []byte(after)},
	})
	if got.Incomplete || len(got.Changes) != 1 || len(got.Changes[0].Attrs) != 1 {
		t.Fatalf("CloudFormation changes: %+v", got)
	}
	attr := got.Changes[0].Attrs[0]
	if attr.Path != "Enabled" || attr.Status != "changed" || !reflect.DeepEqual(attr.Before, attr.After) {
		t.Fatalf("same class and changed value: %+v", attr)
	}
}

func readDiffFile(t *testing.T, path, source string) *iac.ResourceSet {
	t.Helper()
	set, err := iac.ReadFile(context.Background(), path, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestDiffResourcesDeclinesAbsoluteModuleScope(t *testing.T) {
	const src = `resource "widget_thing" "shared" { name = "same" }`
	read := func(file string) *iac.ResourceSet {
		set, err := iac.ReadFile(context.Background(), file, []byte(src), iac.WithValues())
		if err != nil {
			t.Fatal(err)
		}
		return set
	}
	got := iac.DiffResources(read("/scope-fixture/old/main.tf"), read("/scope-fixture/new/main.tf"))
	if !got.Incomplete || len(got.Changes) != 1 || got.Changes[0].Reason != "scope-unavailable" || got.Changes[0].Address.Scope != "" {
		t.Fatalf("absolute module scopes: %+v", got)
	}
	mixed := iac.DiffResources(read("/scope-fixture/old/main.tf"), read("new/main.tf"))
	if !mixed.Incomplete || len(mixed.Changes) != 2 {
		t.Fatalf("mixed module scope: %+v", mixed)
	}
	for _, change := range mixed.Changes {
		if change.Status != "unknown" || change.Reason != "scope-unavailable" {
			t.Errorf("scope uncertainty: %+v", change)
		}
	}
	for _, pair := range [][2]string{
		{"C:/fixture/old/main.tf", "D:/fixture/new/main.tf"},
		{`C:\fixture\old\main.tf`, `D:\fixture\new\main.tf`},
		{`\\server\private\old\main.tf`, "//server/private/new/main.tf"},
	} {
		diff := iac.DiffResources(read(pair[0]), read(pair[1]))
		if !diff.Incomplete || len(diff.Changes) != 1 || diff.Changes[0].Address.Scope != "" ||
			diff.Changes[0].Status != "unknown" || diff.Changes[0].Reason != "scope-unavailable" {
			t.Fatalf("foreign absolute scopes: %+v", diff)
		}
	}
}

func TestIFC4ChangesThroughThePublicPort(t *testing.T) {
	const file = "stack.template"
	const base = `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  W:
    Type: Example::Widget::Thing
    Properties:
      Name: a
      Size: 3
      Tags:
        - Key: k
`
	const opaque = `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  W:
    Type: Example::Widget::Thing
    Properties: !If [C, {Name: a}, {Name: b}]
`
	const jsonIntrinsic = `{"AWSTemplateFormatVersion":"2010-09-09","Resources":{"W":{"Type":"Example::Widget::Thing","Properties":{
  "Name":{"Ref":"P"},"Size":{"Fn::Sub":"n-${Q}"},"Tags":[{"Key":"k"}]}}}}`
	yamlIntrinsic := strings.NewReplacer("Name: a", "Name: !Ref P", "Size: 3", `Size: !Sub "n-${Q}"`).Replace(base)
	change := func(t *testing.T, before, after string) iac.ChangeSet {
		t.Helper()
		return iac.DiffResources(readDiffFile(t, file, before), readDiffFile(t, file, after), iac.ResourceSources{
			Before: map[string][]byte{file: []byte(before)}, After: map[string][]byte{file: []byte(after)},
		})
	}
	imported, err := iac.ImportCatalog(iac.ImportRequest{Dir: t.TempDir(), SchemaZip: cfnImportZip(t), Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := iac.OpenCatalog(imported.Path)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := catalog.Contract("aws/cloudformation", imported.Versions[0], "Example::Widget::Thing")
	if err != nil {
		t.Fatal(err)
	}
	classes := make(map[string]string)
	for _, attr := range contract.Attributes {
		if attr.Replacement != nil {
			classes[attr.Path] = attr.Replacement.Class
		}
	}
	for _, tc := range []struct {
		name, before, after, want string
	}{
		{"unchanged", base, base, ""},
		{"create only", base, strings.Replace(base, "Name: a", "Name: b", 1), "Name:changed:replace"},
		{"conditional", base, strings.Replace(base, "Size: 3", "Size: 4", 1), "Size:changed:conditional"},
		{"both", base, strings.NewReplacer("Name: a", "Name: b", "Size: 3", "Size: 4").Replace(base), "Name:changed:replace Size:changed:conditional"},
		{"nested create only", base, strings.Replace(base, "Key: k", "Key: z", 1), "Tags[*].Key:changed:replace"},
		{"removed", base, strings.Replace(base, "      Size: 3\n", "", 1), "Size:removed:conditional"},
		{"added", strings.Replace(base, "      Name: a\n", "", 1), base, "Name:added:replace"},
		{"reference", base, strings.Replace(base, "Name: a", "Name: !Ref P", 1), "Name:changed:replace"},
		{"intrinsic text", yamlIntrinsic, strings.Replace(yamlIntrinsic, "n-${Q}", "m-${Q}", 1), "Size:changed:conditional"},
		{"cross syntax", jsonIntrinsic, yamlIntrinsic, ""},
		{"quoting and order", base, strings.Replace(base, "      Name: a\n      Size: 3", `      Size: "3"
      Name: "a"`, 1), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := change(t, tc.before, tc.after)
			var paths []string
			for _, resource := range got.Changes {
				for _, attr := range resource.Attrs {
					paths = append(paths, attr.Path+":"+attr.Status+":"+classes[attr.Path])
				}
			}
			slices.Sort(paths)
			if got.Incomplete || strings.Join(paths, " ") != tc.want {
				t.Fatalf("changes: %v (%+v), want %q", paths, got, tc.want)
			}
		})
	}
	for _, pair := range [][2]string{{opaque, base}, {base, opaque}, {opaque, opaque}} {
		got := change(t, pair[0], pair[1])
		if !got.Incomplete || len(got.Changes) != 1 || got.Changes[0].Reason != "opaque-property" || len(got.Changes[0].Attrs) != 0 {
			t.Fatalf("opaque properties establish no delta: %+v", got)
		}
	}
}

func TestDiffResourcesNeverComparesOrEmitsOptionalValues(t *testing.T) {
	const file = "module/main.tf"
	const src = `resource "widget_thing" "one" { name = "read by class" }`
	before, after := readDiffFile(t, file, src), readDiffFile(t, file, src)
	classOnly := iac.DiffResources(before, after)
	before.Resources[0].Attrs[0].Value = "opaque-previous-value"
	after.Resources[0].Attrs[0].Value = map[string]string{"secret": "opaque-next-value"}
	withValues := iac.DiffResources(before, after)
	wire, err := json.Marshal(withValues)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(withValues, classOnly) || strings.Contains(string(wire), "opaque-") {
		t.Fatalf("optional values influenced the change set: %s", wire)
	}
}

func TestDiffResourcesWithholdsAbsenceOnIncompleteEvidence(t *testing.T) {
	before := readDiffFile(t, "module/main.tf", `resource "widget_thing" "one" {}`)
	after := readDiffFile(t, "module/main.tf", "# deliberately empty\n")
	known := iac.DiffResources(before, after)
	if known.Incomplete || len(known.Changes) != 1 || known.Changes[0].Status != "removed" {
		t.Fatalf("closed input set: %+v", known)
	}
	for _, incomplete := range []*iac.ResourceSet{
		nil,
		{},
		{Evidence: iac.ReadEvidence{Unread: []string{"module/main.tf"}}},
		{Evidence: after.Evidence, Dropped: []iac.Dropped{{Name: "one"}}},
	} {
		got := iac.DiffResources(before, incomplete)
		if !got.Incomplete || len(got.Changes) != 1 ||
			got.Changes[0].Status != "unknown" || got.Changes[0].Reason != "after-unread" {
			t.Fatalf("absence inferred across a refused input: %+v", got)
		}
	}
}

func TestDiffResourcesWithholdsAmbiguousAddresses(t *testing.T) {
	const src = `resource "widget_thing" "one" {}`
	before := readDiffFile(t, "module/main.tf", src)
	after := readDiffFile(t, "module/second.tofu", src)
	after.Resources = append(after.Resources, readDiffFile(t, "module/third.tofu", src).Resources[0])
	got := iac.DiffResources(before, after)
	if !got.Incomplete || len(got.Changes) != 1 ||
		got.Changes[0].Status != "unknown" || got.Changes[0].Reason != "ambiguous-address" {
		t.Fatalf("duplicate declarations at the same address: %+v", got)
	}
}

func TestDiffResourcesWithholdsMismatchedCloudFormationSource(t *testing.T) {
	const name = "template.yaml"
	const src = `Resources:
  Example:
    Type: AWS::Example::Thing
    Properties:
      Enabled: true
`
	mismatch := strings.Replace(src, "Enabled", "Visible", 1)
	got := iac.DiffResources(readDiffFile(t, name, src), readDiffFile(t, name, src), iac.ResourceSources{
		Before: map[string][]byte{name: []byte(src)},
		After:  map[string][]byte{name: []byte(mismatch)},
	})
	if !got.Incomplete || len(got.Changes) != 1 || got.Changes[0].Status != "unknown" ||
		got.Changes[0].Reason != "source-mismatch" || len(got.Changes[0].Attrs) != 0 {
		t.Fatalf("snapshot evidence differs from the corresponding read: %+v", got)
	}
}

func TestDiffResourcesObservesMultiplicityTransitions(t *testing.T) {
	read := func(t *testing.T, meta string) *iac.ResourceSet {
		t.Helper()
		return readDiffFile(t, "infra/main.tf", "resource \"widget_thing\" \"one\" {\n"+meta+"\n}")
	}
	wire := func(t *testing.T, got iac.ChangeSet) (string, map[string]string) {
		t.Helper()
		if got.Incomplete || len(got.Changes) != 1 {
			t.Fatalf("expected one complete declaration comparison: %+v", got)
		}
		raw, err := json.Marshal(got.Changes[0])
		if err != nil {
			t.Fatal(err)
		}
		var out struct {
			Status       string            `json:"status"`
			Multiplicity map[string]string `json:"multiplicity"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if len(got.Changes[0].Attrs) != 0 {
			t.Fatalf("multiplicity reported as an ordinary attribute: %+v", got)
		}
		return out.Status, out.Multiplicity
	}
	for _, tc := range []struct {
		name, before, after     string
		beforeKind, afterKind   string
		beforeClass, afterClass string
	}{
		{"count to for_each", "count = 2", "for_each = var.instances", "count", "for_each", "literal", "reference"},
		{"single to count", "", "count = 2", "single", "count", "", "literal"},
		{"count class transition", "count = 2", "count = var.instances", "count", "count", "literal", "reference"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, change := wire(t, iac.DiffResources(read(t, tc.before), read(t, tc.after)))
			if status != "changed" || change["status"] != "changed" || change["before_kind"] != tc.beforeKind ||
				change["after_kind"] != tc.afterKind || change["before_class"] != tc.beforeClass ||
				change["after_class"] != tc.afterClass || change["reason"] != "" {
				t.Fatalf("multiplicity evidence: %s %+v", status, change)
			}
		})
	}
	t.Run("single unchanged", func(t *testing.T) {
		got := iac.DiffResources(read(t, ""), read(t, ""))
		if got.Incomplete || len(got.Changes) != 0 {
			t.Fatalf("single declaration has no multiplicity transition: %+v", got)
		}
	})
	t.Run("retained class with unknown value", func(t *testing.T) {
		status, change := wire(t, iac.DiffResources(read(t, "count = 2"), read(t, "count = 3")))
		if status != "unknown" || change["status"] != "unknown" || change["reason"] != "value-not-comparable" {
			t.Fatalf("withheld multiplicity evidence: %s %+v", status, change)
		}
	})
}

func TestDiffResourcesValidatesSnapshotsBeforeCreditingAbsence(t *testing.T) {
	const file = "template.yaml"
	const present = `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  W:
    Type: AWS::Example::Thing
`
	const absent = `AWSTemplateFormatVersion: "2010-09-09"
Resources: {}
`
	for _, tc := range []struct {
		name, before, after, beforeSnapshot, afterSnapshot, want, reason string
	}{
		{"reported absence after", present, absent, present, present, "unknown", "source-mismatch"},
		{"reported absence before", absent, present, present, present, "unknown", "source-mismatch"},
		{"genuine removed declaration", present, absent, present, absent, "removed", ""},
		{"genuine added declaration", absent, present, absent, present, "added", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := iac.DiffResources(readDiffFile(t, file, tc.before), readDiffFile(t, file, tc.after), iac.ResourceSources{
				Before: map[string][]byte{file: []byte(tc.beforeSnapshot)},
				After:  map[string][]byte{file: []byte(tc.afterSnapshot)},
			})
			if got.Incomplete != (tc.reason != "") || len(got.Changes) != 1 ||
				got.Changes[0].Status != tc.want || got.Changes[0].Reason != tc.reason {
				t.Fatalf("snapshot inventory evidence: %+v", got)
			}
		})
	}
	t.Run("another declaration conflicts with the same document", func(t *testing.T) {
		observed := readDiffFile(t, file, present)
		extra := present + "  X:\n    Type: AWS::Example::Thing\n"
		got := iac.DiffResources(observed, observed, iac.ResourceSources{
			Before: map[string][]byte{file: []byte(present)},
			After:  map[string][]byte{file: []byte(extra)},
		})
		if !got.Incomplete || len(got.Changes) != 1 ||
			got.Changes[0].Status != "unknown" || got.Changes[0].Reason != "source-mismatch" {
			t.Fatalf("snapshot must reproduce the whole document inventory: %+v", got)
		}
	})
	t.Run("snapshot does not close an unread fact set", func(t *testing.T) {
		before := readDiffFile(t, file, present)
		after := readDiffFile(t, file, absent)
		after.Evidence.Read = nil
		after.Evidence.Unread = []string{file}
		got := iac.DiffResources(before, after, iac.ResourceSources{
			Before: map[string][]byte{file: []byte(present)},
			After:  map[string][]byte{file: []byte(absent)},
		})
		if !got.Incomplete || len(got.Changes) != 1 ||
			got.Changes[0].Status != "unknown" || got.Changes[0].Reason != "after-unread" {
			t.Fatalf("a snapshot cannot substitute for a complete read: %+v", got)
		}
	})
}
