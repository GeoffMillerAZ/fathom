package extractor

import "testing"

// B31: CloudFormation resolves a ${Name} that is a key of the Fn::Sub
// variable map to that map's value, before any resource of the same name.
func TestCFNSubVariableMapShadowsResource(t *testing.T) {
	x, err := NewDocDialectExtractor("cloudformation")
	if err != nil {
		t.Fatal(err)
	}
	src := `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  Queue:
    Type: AWS::SQS::Queue
  Topic:
    Type: AWS::SNS::Topic
  Alarm:
    Type: AWS::CloudWatch::Alarm
    Properties:
      AlarmActions:
        - !Sub ["arn:${AWS::Partition}:sns:${AWS::Region}:${AWS::AccountId}:${Queue}", {Queue: !Ref Topic}]
      OKActions:
        - !Sub ["${Queue.Arn}-${Topic}", {Other: x}]
`
	res, err := x.ExtractDoc("svc", "template.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	// ${Queue} in AlarmActions is the map variable; OKActions has no Queue
	// variable, so ${Queue.Arn} and ${Topic} name the resources.
	want := map[string]int{"Queue": 13, "Topic": 13}
	got := map[string]int{}
	for _, r := range res.Refs {
		if r.From == "Alarm" && r.Edge == "sub" {
			got[r.To] = r.Line
		}
	}
	if len(got) != len(want) || got["Queue"] != want["Queue"] || got["Topic"] != want["Topic"] {
		t.Errorf("sub refs = %v, want %v", got, want)
	}
}
