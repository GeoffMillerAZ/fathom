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
)

// mutantInput is one input in parts: each part states one resource, or one property of one. A mutant is the input
// with one part removed.
type mutantInput struct {
	path, head, sep, tail string
	parts                 []string
}

var mutantInputs = []mutantInput{
	{
		path: "kube.yaml", sep: "---\n",
		parts: []string{
			"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n",
			"apiVersion: v1\nkind: Service\nmetadata:\n  name: b\n",
			"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: c\n",
		},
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

// resourceLister lists resources and their top level properties with Ruby's YAML and JSON parsers, never with
// this module. A Kubernetes object lists no property: the reader's attribute paths are not its fields.
const resourceLister = `
require "yaml"; require "json"
path = ARGV[0]
out = []
docs = path.end_with?(".json") ? [JSON.parse(File.read(path))] : YAML.load_stream(File.read(path))
docs.compact.each do |d|
  if d["apiVersion"]
    out << "#{d["apiVersion"]}/#{d["kind"]} #{d["metadata"]["name"]}"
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
	ruby, err := exec.LookPath("ruby")
	if err != nil {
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
		if strings.Contains(r.Type, "/") {
			continue
		}
		for _, a := range r.Attrs {
			head, _, _ := strings.Cut(a.Path, ".")
			head, _, _ = strings.Cut(head, "[")
			list = append(list, id+" "+head)
		}
	}
	slices.Sort(list)
	return slices.Compact(list)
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
			for _, record := range iac.ProjectResourceCoverage(set) {
				records++
				if record.State != coverage.Vouched {
					t.Logf("%s: cut %d: %s %q", in.path, i, record.State, record.Grounds)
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
	}
	got := fmt.Sprintf("mutants %d, resources records %d vouched %d compared %d false %d",
		mutants, records, vouched, compared, falseVouched)
	if want := "mutants 15, resources records 15 vouched 11 compared 11 false 0"; got != want {
		t.Errorf("reading changed: %s", got)
	}
}
