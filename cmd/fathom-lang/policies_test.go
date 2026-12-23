package main

import (
	"strings"
	"testing"
)

func TestResourcesPolicies(t *testing.T) {
	root := writeTree(t, map[string]string{"p.json": `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"s3:GetObject","Resource":"arn:aws:s3:::hidden-name",
"Condition":{"StringEquals":{"idp.example.com:sub":"hidden-value"}}}]}`})
	supervised, stderr, code := runCmd(t, "resources", "-policies", "-root", root, "p.json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{`"pattern": "s3:GetObject"`, `"class": "withheld"`} {
		if !strings.Contains(supervised, want) {
			t.Errorf("no %s in %s", want, supervised)
		}
	}
	if strings.Contains(supervised, "hidden") || strings.Contains(supervised, "idp.example") {
		t.Errorf("output holds source text: %s", supervised)
	}
	direct, _, _ := runCmd(t, "resources", "-policies", "-in-process", "-root", root, "p.json")
	if direct != supervised {
		t.Errorf("in-process output differs:\n%s\n%s", direct, supervised)
	}
	if _, _, code := runCmd(t, "resources", "-policies", "-values", "-root", root, "p.json"); code != 2 {
		t.Errorf("-policies -values exit %d, want 2", code)
	}
}
