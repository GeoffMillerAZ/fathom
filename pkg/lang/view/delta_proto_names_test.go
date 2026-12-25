package view_test

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestProtoNestedDeltaTellsSameNamesApart(t *testing.T) {
	src := []byte("syntax = \"proto3\";\nmessage A { message I {} }\nmessage B { message I {} }\n" +
		"service S { rpc Get(A) returns (B); }\nservice T { rpc Get(A) returns (B); }\n")
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	got, err := reader.Extract(context.Background(), lang.File{Path: "n.proto", Src: src})
	if err != nil || got.Incomplete || got.Skipped != "" {
		t.Fatalf("could not read the file: %v, %#v", err, got)
	}
	doc := view.Delta("n.proto", got, got, view.Sources{Before: src, After: src})
	missing := false
	for _, r := range doc.Residuals {
		if r.Reason == "unknown-occurrence" {
			t.Errorf("same names still share a key: %+v", doc.Residuals)
		}
		missing = missing || r.Reason == "no-fingerprint"
	}
	if !missing {
		t.Errorf("want no-fingerprint: %+v", doc.Residuals)
	}
}
