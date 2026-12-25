package lang_test

import (
	"context"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// TestShellSignatureIsNameOnly: a shell function's Signature is its name and
// "()", and no source text of the script reaches a Signature.
func TestShellSignatureIsNameOnly(t *testing.T) {
	const src = "#!/bin/sh\n" +
		"a() { :; }\n" +
		"function b { :; }\n" +
		"function c() ( : )\n" +
		"export T=SENTINEL\n" +
		"# SENTINEL in a comment\n" +
		"cat <<EOF\nSENTINEL in a heredoc\nEOF\n"
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	res, err := r.Extract(context.Background(), lang.File{Path: "bin/run.sh", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"a": "a()", "b": "b()", "c": "c()"}
	got := map[string]string{}
	for _, s := range res.Symbols {
		if strings.Contains(s.Signature, "SENTINEL") {
			t.Errorf("%s: Signature holds the sentinel", s.Name)
		}
		if _, ok := want[s.Name]; ok {
			got[s.Name] = s.Signature
		}
	}
	for name, sig := range want {
		if got[name] != sig {
			t.Errorf("%s: Signature = %q, want %q", name, got[name], sig)
		}
	}
}
