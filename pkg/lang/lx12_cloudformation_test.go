package lang_test

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// LX-12 grades positions and grounds, including distinct occurrences on the same line.
// A declaration of the wrong kind cannot satisfy a local intrinsic.
func TestLX12CloudFormationUnbound(t *testing.T) {
	const yaml = `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Bucket: {Type: String}
Conditions:
  Active: !Equals [!Ref Bucket, yes]
Resources:
  Present: {Type: "AWS::S3::Bucket"}
  App:
    Type: AWS::S3::Bucket
    Condition: Absent
    DependsOn: [Present, Gone, Gone, Bucket]
    Properties:
      Known: [!Ref Present, !Ref Bucket, !Ref AWS::Region, !Ref AWS::NoValue]
      Unknown: [!Ref Missing, !Ref Missing, !GetAtt Bucket.Arn]
      Choice: !If [NoFlag, !Ref Present, !Ref Other]
      Computed: {Ref: {Fn::Sub: "Thing${Suffix}"}}
      Alias: {Fn::Sub: ["${Local}", {Local: !Ref Bucket}]}
      Hidden: !Ref "https://example.invalid/hidden"
Outputs:
  Item:
    Condition: Active
    Value:
      Fn::GetAtt: [NoResource, Arn]
  Other:
    Value: {Ref: Omitted}
`
	const js = `{
  "Resources":{"Job":{"Type":"AWS::S3::Bucket",
    "DependsOn":"NoQueue",
    "Properties":{"Name":{"Ref":"M\u0069ssing"},"Tags":{"Fn::If":["Gone",0,1]}}
  }},
  "Outputs":{"Result":{"Value":{"Fn::GetAtt":"Absent.Name"}}}
}`
	missing := func(owner, edge string, line int) lang.Unresolved {
		return lang.Unresolved{From: "u." + owner, Edge: edge, Reason: "not-declared-in-source", Line: line}
	}
	r := newReader(t)
	for _, tc := range []struct {
		path, source string
		want         []lang.Unresolved
		bound        int
	}{
		{"u.yaml", yaml, []lang.Unresolved{
			missing("App", "condition", 10),
			missing("App", "depends_on", 11), missing("App", "depends_on", 11), missing("App", "depends_on", 11),
			missing("App", "getatt", 14), missing("App", "ref", 14), missing("App", "ref", 14),
			missing("App", "condition", 15), missing("App", "ref", 15),
			missing("Item", "getatt", 23), missing("Other", "ref", 25),
		}, 4},
		{"u.json", js, []lang.Unresolved{
			missing("Job", "depends_on", 3), missing("Job", "condition", 4), missing("Job", "ref", 4), missing("Result", "getatt", 6),
		}, 0},
	} {
		t.Run(tc.path, func(t *testing.T) {
			got := extract(t, r, tc.path, tc.source)
			if got.Dialect != "cloudformation" || got.Skipped != "" || got.Incomplete {
				t.Fatalf("invalid read: %+v", got)
			}
			if !slices.Equal(got.Unresolved, tc.want) {
				t.Errorf("unresolved = %+v, want %+v", got.Unresolved, tc.want)
			}
			if len(got.References) != tc.bound {
				t.Errorf("changed graph: %+v", got.References)
			}
			for _, ref := range got.References {
				if ref.ToKey == "" {
					t.Errorf("invented arc: %+v", ref)
				}
			}
			checkJoins(t, got)
		})
	}
}

// YAML 1.1 treats plain off/yes as booleans. Quoting a scalar or using
// the short !Ref form gives it string semantics in CloudFormation.
func TestLX12CloudFormationScalarClasses(t *testing.T) {
	const source = `Resources:
  Job:
    Type: AWS::S3::Bucket
    Properties:
      NotNames: [{Ref: true}, {Ref: 42}, {Ref: off}, {Ref: YES}, {Ref: !!int 11}, {Ref: false}]
      Names: [{Ref: '42'}, {Ref: "false"}, !Ref 4, !Ref false, {Ref: !!str yes}, {Ref: "on"}]
      List: {Fn::GetAtt: [true, Arn]}
      If: {Fn::If: [123, 0, 1]}
      Mapping: {Ref: {Fn::Join: ["", [A, B]]}}
      Numbers: [{Ref: 012}, {Ref: 0b10}, {Ref: 0xAB}, {Ref: 9999999999999999999999999}, {Fn::GetAtt: true}]
      MoreNames: [{Ref: 009}, {Ref: 1e3}, {Ref: 0o10}, {Ref: 0B01}, {Ref: 0X0}]
`
	got := extract(t, newReader(t), "u.yaml", source)
	if len(got.Unresolved) != 11 || len(got.References) != 0 {
		t.Fatalf("unresolved: %+v references: %+v", got.Unresolved, got.References)
	}
	for i, u := range got.Unresolved {
		wantLine := 6
		if i >= 6 {
			wantLine = 11
		}
		if u.Edge != "ref" || u.Line != wantLine || u.Raw != "" || u.Reason != "not-declared-in-source" {
			t.Errorf("unexpected disclosure: %+v", u)
		}
	}
}
