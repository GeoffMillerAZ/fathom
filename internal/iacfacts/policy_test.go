package iacfacts

import (
	"reflect"
	"testing"
)

func TestPolicyDocumentReadsClassesAndKeys(t *testing.T) {
	src := `{"Version":"2012-10-17","Statement":{"Effect":"Deny","NotAction":["s3:Get*","*","nonsense"],
"Resource":["*","arn:aws:s3:::b","arn:aws:s3:::b/*"],"Principal":{"AWS":"arn:aws:iam::111122223333:root"},
"Condition":{"StringEquals":{"aws:PrincipalTag/team":"v","idp.example.com:sub":"v","aws:SourceIp":"v"}}}}`
	set, err := ReadPolicyFile("p.json", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := set.Statements[0]
	if !set.Complete || !s.Complete || s.Effect != "Deny" || s.ActionElement != "NotAction" {
		t.Fatalf("statement %+v", s)
	}
	actions := []PolicyMember{{Class: "all"}, {Class: "pattern", Pattern: "s3:Get*"}, {Class: "withheld"}}
	if !reflect.DeepEqual(s.Actions, actions) {
		t.Fatalf("actions %+v", s.Actions)
	}
	keys := []PolicyConditionKey{
		{Class: "named", Key: "aws:PrincipalTag", Cut: true},
		{Class: "named", Key: "aws:SourceIp"},
		{Class: "withheld"},
	}
	if !reflect.DeepEqual(s.Conditions[0].Keys, keys) {
		t.Fatalf("keys %+v", s.Conditions[0].Keys)
	}
}

func TestPolicyCloudFormationNamesComputedMembers(t *testing.T) {
	src := `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  R:
    Type: AWS::IAM::Role
    Properties:
      AssumeRolePolicyDocument:
        Statement:
          - {Effect: Allow, Action: "sts:AssumeRole", Principal: {Service: !Ref S}}
          - !If [c, {Effect: Allow, Action: "sts:TagSession", Resource: !GetAtt B.Arn}, !Ref "AWS::NoValue"]
          - {Effect: Allow, Action: !Ref A, Resource: !Sub "x${y}"}
`
	set, err := ReadPolicyFile("t.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Statements) != 3 {
		t.Fatalf("set %+v", set)
	}
	a, b, c := set.Statements[0], set.Statements[1], set.Statements[2]
	if !a.Complete || a.Principals[0].Class != "reference" {
		t.Fatalf("a %+v", a)
	}
	if b.Complete || b.Resources[0].Class != "reference" || b.Incomplete[0].Reason != "conditional" {
		t.Fatalf("b %+v", b)
	}
	if c.Complete || len(c.Incomplete) != 2 || c.Incomplete[0].Intrinsic != "Ref" || c.Incomplete[1].Intrinsic != "Fn::Sub" {
		t.Fatalf("c %+v", c)
	}
}

func TestPolicyCloudFormationDisclosesUnreadDocuments(t *testing.T) {
	src := `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  Q: {Type: "AWS::SQS::QueuePolicy", Properties: {PolicyDocument: !Sub "{Statement: [{Effect: Allow}]}"}}
  F: {Type: "AWS::Serverless::Function", Properties: {Policies: [AWSLambdaRole, {S3ReadPolicy: {BucketName: b}}]}}
`
	set, err := ReadPolicyFile("t.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if set.Complete || len(set.Unread) != 2 || set.Unread[0].Intrinsic != "Fn::Sub" || set.Unread[1].Reason != "sam-shorthand" {
		t.Fatalf("set %+v", set)
	}
}

func TestPolicySAMResourcePolicyGapsAreNeverSilent(t *testing.T) {
	const head = "AWSTemplateFormatVersion: \"2010-09-09\"\n"
	api := func(kind, body string) string {
		return head + "Resources:\n  A:\n    Type: AWS::Serverless::" + kind + "\n    " + body + "\n"
	}
	other := "Resources:\n  B: {Type: \"AWS::S3::Bucket\"}\n"
	for name, src := range map[string]string{
		"properties":       api("Api", `Properties: !If [c, {Auth: {ResourcePolicy: {}}}, {}]`),
		"properties-long":  api("HttpApi", `Properties: {"Fn::If": [c, {Auth: {ResourcePolicy: {}}}, {}]}`),
		"properties-other": api("Api", `Properties: !Ref P`),
		"auth":             api("Api", `Properties: {Auth: !If [c, {ResourcePolicy: {}}, {}]}`),
		"auth-merge":       api("Api", `Properties: {Auth: {<<: *a}}`),
		"globals":          head + "Globals: {Api: {Auth: {ResourcePolicy: {}}}}\n" + other,
		"globals-computed": head + "Globals: {Api: {Auth: !Ref P}}\n" + other,
		"function":         api("Function", `Properties: !If [c, {Policies: [{Statement: []}, {S3ReadPolicy: {}}]}, {}]`),
	} {
		if name == "auth-merge" {
			src = head + "x: &a {}\n" + src[len(head):]
		}
		set, err := ReadPolicyFile("t.yaml", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if set.Complete || len(set.Unread) == 0 || set.SyntaxErrors != 0 {
			t.Errorf("%s: %+v", name, set)
		}
	}
}

func TestPolicyUnknownOperatorIsIncomplete(t *testing.T) {
	src := `{"Version":"2012-10-17","Statement":{"Effect":"Allow","Action":"s3:GetObject","Condition":{"StringMatches":{"aws:SourceIp":"v"}}}}`
	set, err := ReadPolicyFile("p.json", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := set.Statements[0]
	if s.Complete || len(s.Incomplete) != 1 || s.Incomplete[0].Reason != "unknown-operator" || s.Conditions[0].Operator != "" {
		t.Fatalf("statement %+v", s)
	}
}

func TestPolicyIsFoundByShape(t *testing.T) {
	src := `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  R:
    Type: Custom::Thing
    Properties:
      "not a name":
        - Doc: {Statement: [{Effect: Allow, Action: "s3:GetObject"}]}
      Other: {Statement: {ByteMatchStatement: {}}}
      Hidden: {Statement: !Ref P}
`
	set, err := ReadPolicyFile("t.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Statements) != 1 || set.Statements[0].Property != "?[*].Doc" || !set.Statements[0].Complete {
		t.Fatalf("set %+v", set)
	}
	if set.Complete || len(set.Unread) != 1 || set.Unread[0].Reason != "computed" {
		t.Fatalf("unread %+v", set.Unread)
	}
}

func TestPolicyTextSplitAcrossJoinFragmentsIsUnread(t *testing.T) {
	const head = "AWSTemplateFormatVersion: \"2010-09-09\"\nResources:\n  Q:\n    Type: AWS::SQS::QueuePolicy\n    Properties:\n      "
	for name, doc := range map[string]string{
		"fragments":  `PolicyDocument: !Join ["", ['{"Statement":[{', !Ref P, '"Effect":"Allow"}]}']]`,
		"split-word": `PolicyDocument: {"Fn::Join": ["", ['{"State', 'ment":[{"Eff', 'ect":"Allow"}]}']]}`,
		"delimiter":  `PolicyDocument: !Join [fec, ['{"Statement":[{"Ef', 't":"Allow"}]}']]`,
		"nested":     `PolicyDocument: !Join ["", ['{"Statement":[', !If [c, '{"Effect":"Allow"}', '{}'], ']}']]`,
	} {
		set, err := ReadPolicyFile("t.yaml", []byte(head+doc+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if set.Complete || len(set.Unread) != 1 || set.Unread[0].Reason != "policy-text" || set.Unread[0].Intrinsic != "Fn::Join" {
			t.Errorf("%s: %+v", name, set)
		}
	}
}
