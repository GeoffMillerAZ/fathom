package view_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func cloudFiles(t *testing.T, parent string) []view.FileResult {
	t.Helper()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var files []view.FileResult
	for _, file := range []struct{ name, src string }{
		{"infra/main.yaml", "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n" + parent},
		{"infra/child.yaml", "Resources:\n  Bucket:\n    Type: AWS::S3::Bucket\n"},
		{"apps/child.json", `{"Resources":{"Queue":{"Type":"AWS::SQS::Queue"}}}`},
	} {
		res, err := r.Extract(context.Background(), lang.File{Path: file.name, Src: []byte(file.src)})
		if err != nil || res.Dialect != "cloudformation" {
			t.Fatalf("%s: %s %v", file.name, res.Dialect, err)
		}
		files = append(files, view.FileResult{Path: file.name, Result: res})
	}
	return files
}

func TestCloudFormationLocations(t *testing.T) {
	files := cloudFiles(t, `  Site:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: ./child.yaml
  Worker:
    Type: AWS::Serverless::Application
    Properties:
      Location: ../apps/child.json
  Dynamic:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: !Sub 'https://private.invalid/${Stage}/stack.yaml'
  Hosted:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: https://private.invalid/stack.yaml
  Signed:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: https://private.invalid/path.yaml?token=withheldvalue
  App:
    Type: AWS::Serverless::Application
    Properties:
      Location:
        ApplicationId: arn:aws:serverlessrepo:eu-west-1:123456789012:applications/withheldapp
        SemanticVersion: 12.34.56
  Alias:
    Type: AWS::Serverless::Application
    Properties:
      Location: {ApplicationId: !Ref Arn, SemanticVersion: !Ref Version}
  Decoy:
    Type: AWS::S3::Bucket
    Properties:
      TemplateURL: child.yaml
`)
	links := view.Links(files)
	entries := view.Inventory(files)
	body, err := json.Marshal([]any{files, links, entries})
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private.invalid", "withheldvalue", "withheldapp", "12.34.56", "${Stage}"} {
		if strings.Contains(string(body), secret) {
			t.Error("location or payload escaped")
		}
	}
	if len(links) != 7 || len(entries) != 5 {
		t.Fatalf("got %d links and %d input rows, want 7 and 5", len(links), len(entries))
	}
	for _, l := range links {
		if l.Family != "cloudformation" || l.From.Path != "infra/main.yaml" || l.From.Key == "" || l.Strategy != "repo-path" {
			t.Errorf("source: %+v", l)
		}
		switch l.Line {
		case 6, 10:
			want := "infra/child.yaml"
			if l.Line == 10 {
				want = "apps/child.json"
			}
			if l.Status != "linked" || l.To == nil || l.To.Path != want || l.To.Key == "" || l.Edge != map[int]string{6: "nested_stack", 10: "nested_application"}[l.Line] {
				t.Errorf("local: %+v", l)
			}
		case 14, 18, 22, 26, 32:
			reason := "remote"
			if l.Line == 14 {
				reason = "needs-render"
			}
			if l.Status != "unknown" || l.To != nil || l.Reason != reason {
				t.Errorf("refusal: %+v", l)
			}
		default:
			t.Errorf("unexpected site: %+v", l)
		}
	}
	for i, e := range entries {
		if e.Kind != "cloudformation-template" || e.Reference != "" || e.Source.Entity == "" || e.Source.Line != []int{14, 18, 22, 26, 32}[i] || e.PinClass != []string{"unknown", "unpinned", "unknown", "tag", "unknown"}[i] {
			t.Errorf("inventory: %+v", e)
		}
	}
	for i := range files {
		b, err := json.Marshal(files[i].Result)
		if err != nil {
			t.Fatal(err)
		}
		var round lang.Result
		if err := json.Unmarshal(b, &round); err != nil {
			t.Fatal(err)
		}
		files[i].Result = round
	}
	slices.Reverse(files)
	if !reflect.DeepEqual(links, view.Links(files)) || !reflect.DeepEqual(entries, view.Inventory(files)) {
		t.Error("wire round trip or input order changed the views")
	}
}

func TestCloudFormationLocationRefusals(t *testing.T) {
	for _, c := range []struct{ label, value, why string }{
		{"outside", "../../child.yaml", "outside-tree"},
		{"absolute", "/infra/child.yaml", "outside-tree"},
		{"self", "main.yaml", "ambiguous"},
		{"expression", "!Ref Child", "needs-render"},
		{"long form", "{Fn::Sub: 'child.yaml'}", "needs-render"},
		{"duplicate", "child.yaml\n      TemplateURL: child.yaml", "ambiguous"},
		{"non-string", "42", "unreadable"},
		{"missing property", "null", "unreadable"},
	} {
		t.Run(c.label, func(t *testing.T) {
			files := cloudFiles(t, "  Child:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      TemplateURL: "+c.value+"\n")
			links := view.Links(files)
			if len(links) != 1 || links[0].Status != "unknown" || links[0].To != nil || links[0].Reason != c.why {
				t.Fatalf("got %+v, want unknown %s", links, c.why)
			}
		})
	}
	files := cloudFiles(t, "  Child:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      TemplateURL: child.yaml\n")
	for _, tc := range []struct {
		label  string
		files  []view.FileResult
		status string
	}{
		{"deleted", files[:1], "missing"},
		{"duplicate target", append(slices.Clone(files), files[1]), "unknown"},
		{"duplicate source", append(slices.Clone(files), files[0]), "unknown"},
		{"unreadable", []view.FileResult{files[0], {Path: files[1].Path, Err: "unreadable"}}, "unknown"},
		{"wrong dialect", []view.FileResult{files[0], {Path: files[1].Path, Result: lang.Result{Dialect: "yaml"}}}, "unknown"},
	} {
		got := view.Links(tc.files)
		if len(got) == 0 || slices.ContainsFunc(got, func(l view.Link) bool { return l.Status != tc.status || l.To != nil }) {
			t.Errorf("%s: %+v", tc.label, got)
		}
	}
}

func TestCloudFormationLocationInvalidPins(t *testing.T) {
	for _, v := range []string{"https://", "s3:///stack.yaml", "https://invalid host/x", "{ApplicationId: 'arn:whatever', SemanticVersion: 1.2.3}", "{ApplicationId: 'arn:aws:serverlessrepo:us-east-1:123456789012:applications/App', SemanticVersion: 01.2.3}"} {
		files := cloudFiles(t, "  App:\n    Type: AWS::Serverless::Application\n    Properties:\n      Location: "+v+"\n")
		got := view.Inventory(files)
		if len(got) != 1 || got[0].PinClass != "unknown" {
			t.Errorf("invalid location has a pin: %+v", got)
		}
	}
}

func TestCloudFormationLocationRecheck(t *testing.T) {
	files := cloudFiles(t, "  Child:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      TemplateURL: child.yaml\n")
	for _, raw := range []string{"/child.yaml", "https://host.invalid/child.yaml", "../other.yaml", "../${secret}", "not-this.yaml"} {
		files[0].Result.References[0].Raw = raw
		links := view.Links(files)
		if len(links) != 1 || links[0].Status != "unknown" || links[0].To != nil {
			t.Errorf("conflicting written location linked: %+v", links)
		}
	}
}

func TestCloudFormationLocationAmbiguousMapping(t *testing.T) {
	const child = "  Child:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      TemplateURL: child.yaml\n"
	for _, tc := range []struct{ name, body string }{
		{"duplicate resource", child + child},
		{"alias", "  Other:\n    Type: AWS::S3::Bucket\n    Properties:\n      BucketName: &alias child.yaml\n" + strings.Replace(child, "child.yaml", "*alias", 1)},
		{"omitted properties", "  Child:\n    Type: AWS::CloudFormation::Stack\n"},
		{"duplicate properties", child + "    Properties: {TemplateURL: child.yaml}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := cloudFiles(t, tc.body)
			links := view.Links(files)
			if len(links) == 0 || slices.ContainsFunc(links, func(l view.Link) bool { return l.Status != "unknown" || l.To != nil }) {
				t.Fatalf("ambiguous location: %+v", links)
			}
		})
	}
}
