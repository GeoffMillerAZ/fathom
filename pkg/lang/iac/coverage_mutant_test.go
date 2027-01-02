package iac_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// mutantInput is one input in parts: each part states one resource, or one property of one. A mutant is the input
// with one part removed.
type mutantInput struct {
	path, head, sep, tail string
	parts                 []string
}

var mutantInputs = []mutantInput{
	{
		path: "main.tf", head: "resource \"example_item\" \"one\" {\n", tail: "}\n",
		parts: []string{"  name = \"demo\"\n", "  size = 42\n", "  enabled = true\n"},
	},
	{
		path: "Pulumi.yaml", head: "name: fixture\nruntime: yaml\nresources:\n  one:\n    type: example:demo:Item\n    properties:\n",
		parts: []string{"      name: demo\n", "      size: 42\n", "      enabled: true\n"},
	},
	{
		path: "kube.yaml", sep: "---\n",
		parts: []string{
			"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n",
			"apiVersion: v1\nkind: Service\nmetadata:\n  name: b\n",
			"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: c\n",
		},
	},
	{
		path: "pod.yaml", head: "apiVersion: v1\nkind: Pod\nmetadata: {name: worker}\nspec:\n",
		parts: []string{"  hostNetwork: true\n", "  hostPID: false\n", "  serviceAccountName: runner\n"},
	},
	{
		path: "list.yaml", head: `apiVersion: v1
kind: List
items:
- apiVersion: v1
  kind: Pod
  metadata: {name: worker}
  spec:
    containers:
    - name: first
      securityContext:
        runAsNonRoot: true
    - name: second
      securityContext:
        runAsNonRoot: false
`,
		parts: []string{"        privileged: false\n", "        readOnlyRootFilesystem: true\n", "        runAsUser: 1000\n"},
	},
	{
		path: "stack.yaml", head: "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n",
		parts: []string{
			"  A:\n    Type: AWS::S3::Bucket\n",
			"  B:\n    Type: AWS::SQS::Queue\n",
			"  C:\n    Type: AWS::SNS::Topic\n",
		},
	},
	{
		path: "props.yaml", head: "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  A:\n    Type: AWS::S3::Bucket\n    Properties:\n",
		parts: []string{"      BucketName: a\n", "      AccessControl: Private\n", "      Tags: []\n"},
	},
	{
		path: "stack.json", head: `{"AWSTemplateFormatVersion":"2010-09-09","Resources":{`, sep: ",", tail: "}}",
		parts: []string{`"A":{"Type":"AWS::S3::Bucket"}`, `"B":{"Type":"AWS::SQS::Queue"}`},
	},
	{
		path: "main.tf.json", head: `{"resource":{`, sep: ",", tail: "}}",
		parts: []string{`"aws_s3_bucket":{"a":{"bucket":"x"}}`, `"aws_sqs_queue":{"b":{"name":"y"}}`},
	},
	{
		path: "props.tf.json", head: `{"resource":{"aws_s3_bucket":{"a":{`, sep: ",", tail: "}}}}",
		parts: []string{`"bucket":"x"`, `"force_destroy":true`},
	},
}

// resourceLister uses Ruby's YAML and JSON parsers. For the plain Kubernetes
// fixtures, count each written leaf path, including repeats under [*]. The
// fixtures avoid references and images, which also have derived attributes.
const resourceLister = `
require "yaml"; require "json"
def leaves(value, path, out)
  case value
  when Hash
    value.each { |k,v| leaves(v, path.empty? ? k : "#{path}.#{k}", out) }
  when Array
    value.each { |v| leaves(v, "#{path}[*]", out) }
  else
    out << path
  end
end

path = ARGV[0]
out = []
docs = path.end_with?(".json") ? [JSON.parse(File.read(path))] : YAML.load_stream(File.read(path))
docs.compact.each do |d|
  if d["apiVersion"]
    objects = d["kind"] == "List" ? d.fetch("items") : [d]
    objects.each do |obj|
      id = "#{obj.fetch("apiVersion")}/#{obj.fetch("kind")} #{obj.fetch("metadata").fetch("name")}"
      out << id
      attrs = []
      leaves(obj, "", attrs)
      attrs.each { |attr| out << "#{id} #{attr}" }
    end
  elsif path.end_with?("Pulumi.yaml")
    d.fetch("resources").each do |name, resource|
      id = "#{resource.fetch("type")} #{name}"
      out << id
      resource.fetch("properties").each_key { |k| out << "#{id} #{k}" }
    end
  elsif path.end_with?(".tf.json")
    d.fetch("resource", {}).each do |type, names|
      names.each { |name, body| out << "#{type} #{name}"; body.each_key { |k| out << "#{type} #{name} #{k}" } }
    end
  else
    (d["Resources"] || {}).each do |name, r|
      out << "#{r["Type"]} #{name}"
      (r["Properties"] || {}).each_key { |k| out << "#{r["Type"]} #{name} #{k}" }
    end
  end
end
puts JSON.generate(out)
`

func nativeResources(t *testing.T, name, body string) []string {
	t.Helper()
	if strings.HasSuffix(name, ".tf") {
		// Walk the native syntax tree directly. The production extractor
		// also uses HCL, so this checks extraction, not parser independence.
		file, diags := hclsyntax.ParseConfig([]byte(body), name, hcl.InitialPos)
		if diags.HasErrors() {
			t.Fatal(diags)
		}
		var list []string
		for _, b := range file.Body.(*hclsyntax.Body).Blocks {
			id := strings.Join(b.Labels, " ")
			list = append(list, id)
			for k := range b.Body.Attributes {
				list = append(list, id+" "+k)
			}
		}
		slices.Sort(list)
		return list
	}
	ruby, err := exec.LookPath("ruby")
	if err != nil {
		if os.Getenv("FATHOM_COVERAGE_NATIVE") == "1" {
			t.Fatalf("LP2-13 requires ruby: %v", err)
		}
		t.Skip("no ruby for a native listing")
	}
	full := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), ruby, "-e", resourceLister, full).Output()
	if err != nil {
		t.Fatalf("%s: native listing failed: %v", name, err)
	}
	var list []string
	if err := json.Unmarshal(out, &list); err != nil {
		t.Fatal(err)
	}
	slices.Sort(list)
	return list
}

func readResources(set *iac.ResourceSet) []string {
	list := []string{}
	for _, r := range set.Resources {
		id := r.Type + " " + r.Name
		list = append(list, id)
		if r.Tool == iac.ToolKubernetes {
			for _, a := range r.Attrs {
				list = append(list, id+" "+a.Path)
			}
			continue
		}
		var properties []string
		for _, a := range r.Attrs {
			head, _, _ := strings.Cut(a.Path, ".")
			head, _, _ = strings.Cut(head, "[")
			properties = append(properties, id+" "+head)
		}
		slices.Sort(properties)
		list = append(list, slices.Compact(properties)...)
	}
	slices.Sort(list)
	return list
}

// Each mutant removes one resource or one property. A vouched record must list exactly what the native parser
// lists for the mutant. The tally is pinned: it is the published reading of LP2-13.
func TestCoverageDeletionMutants(t *testing.T) {
	mutants, records, vouched, compared, falseVouched := 0, 0, 0, 0, 0
	for _, in := range mutantInputs {
		original := nativeResources(t, in.path, in.head+strings.Join(in.parts, in.sep)+in.tail)
		for i := range in.parts {
			body := in.head + strings.Join(slices.Delete(slices.Clone(in.parts), i, i+1), in.sep) + in.tail
			want := nativeResources(t, in.path, body)
			if slices.Equal(want, original) {
				t.Fatalf("%s: cut %d leaves the native listing unchanged", in.path, i)
			}
			set, err := iac.ReadFile(t.Context(), in.path, []byte(body))
			if err != nil {
				t.Fatalf("%s: cut %d: %v", in.path, i, err)
			}
			mutants++
			projected := iac.ProjectResourceCoverage(set)
			if len(projected) != 1 || projected[0].Path != in.path {
				t.Fatalf("%s: cut %d: want one record for this file, got %v", in.path, i, projected)
			}
			record := projected[0]
			records++
			if strings.HasSuffix(in.path, ".tf.json") {
				grounds := []coverage.Code{coverage.CodeUnreadInput, coverage.CodeUnsupportedForm}
				if set.SyntaxErrors != 0 || record.State != coverage.Partial || !slices.Equal(record.Grounds, grounds) {
					t.Errorf("%s: cut %d: valid Terraform JSON: %d syntax errors, %s %q", in.path, i, set.SyntaxErrors, record.State, record.Grounds)
				}
				continue
			}
			if record.State != coverage.Vouched {
				t.Errorf("%s: cut %d: %s %q", in.path, i, record.State, record.Grounds)
				continue
			}
			vouched++
			if len(want) > 0 {
				compared++
			}
			if have := readResources(set); !slices.Equal(have, want) {
				falseVouched++
				t.Errorf("%s: cut %d: false vouched, read %q, native %q", in.path, i, have, want)
			}
		}
	}
	got := fmt.Sprintf("mutants %d, resources records %d vouched %d compared %d false %d",
		mutants, records, vouched, compared, falseVouched)
	if want := "mutants 27, resources records 27 vouched 23 compared 23 false 0"; got != want {
		t.Errorf("reading changed: %s", got)
	}
}
