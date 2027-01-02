package lang_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// These are positions in the file symbol array, even if two entries
// have identical keys. A method can be declared without its bare name
// matching the qualified spelling published by the reader.
func TestLX12FileCallGrounds(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		path, source string
		want         map[string]string
	}{
		{"u.py", "def same(): pass\ndef same(): pass\ndef unique(): pass\ndef run():\n    same(); same(); unique(); absent()\n",
			map[string]string{"same": "ambiguous-file-match", "unique": "", "absent": "no-file-match"}},
		{"U.java", "class U { int known() { return 1; } int call() { return known() + missing(); } }",
			map[string]string{"known": "no-file-match", "missing": "no-file-match"}},
		{"U.cs", "class U { int Known() { return 1; } int Call() { return Known() + Missing(); } }",
			map[string]string{"Known": "no-file-match", "Missing": "no-file-match"}},
		{"u.go", "package p\nimport f \"fmt\"\nfunc known() {}\nfunc call() { known(); f.Println() }\n",
			map[string]string{"p.known": "", "fmt.Println": "no-file-match"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			result := extract(t, r, tc.path, tc.source)
			if result.Incomplete || result.Skipped != "" || len(result.Unresolved) > 0 || len(result.References) != len(tc.want) {
				t.Fatalf("incomplete or duplicated: %+v", result)
			}
			checkJoins(t, result)
			got := map[string]string{}
			for _, ref := range result.References {
				reason, present := callGround(t, ref)
				got[ref.To] = reason
				if (ref.ToKey == "") != present || ref.Edge != "call" || ref.Line <= 0 {
					t.Errorf("key, ground or position: %+v (%q)", ref, reason)
				}
				if ref.To == "same" && !slices.Equal(ref.Lines, []int{5, 5}) {
					t.Errorf("same-line calls lost: %+v", ref)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("grounds = %v want %v", got, tc.want)
			}
		})
	}
}

func callGround(t *testing.T, r lang.Reference) (string, bool) {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	value, present := fields["to_key_reason"]
	reason, _ := value.(string)
	return reason, present
}

func TestLX12FileGroundsExcludeOtherDocuments(t *testing.T) {
	r := newReader(t)
	for path, source := range map[string]string{
		"Dockerfile": "FROM alpine AS base\nFROM base\nCOPY --from=base /bin /out\n",
		"stack.yaml": "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  Bucket: {Type: 'AWS::S3::Bucket'}\n  Another:\n    Type: AWS::S3::Bucket\n    DependsOn: Bucket\n",
	} {
		result := extract(t, r, path, source)
		if len(result.References) == 0 {
			t.Fatalf("empty control for %s", path)
		}
		for _, ref := range result.References {
			if _, present := callGround(t, ref); present {
				t.Errorf("%s got a file-call reason: %+v", path, ref)
			}
		}
	}
}

// LX-10 withholds the line when the C++ parser recovers a missing member.
// Explaining a missing file key must not fabricate a site for it.
func TestLX12FileGroundWithoutLine(t *testing.T) {
	got := extract(t, newReader(t), "p.cpp", "void test() {\n v.*(member);\n v.real();\n}\n")
	for _, ref := range got.References {
		if ref.To == "v." {
			if ref.ToKey != "" || ref.ToKeyReason != "no-file-match" || ref.Line != 0 || len(ref.Lines) != 0 {
				t.Fatalf("unlocated call %+v", ref)
			}
			return
		}
	}
	t.Fatal("missing recovered reference")
}
