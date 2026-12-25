package main

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// The marks only save time. On texts built from pieces of every shape, the answer equals the rules run over the whole
// text, as they ran before the marks.
func TestRedactMarksChangeNoAnswer(t *testing.T) {
	key, token := "AKIA"+strings.Repeat("Q7", 8), "ghp_"+strings.Repeat("a1", 18)
	pieces := []string{
		key, "ASIA" + strings.Repeat("Z2", 8), token, "github_pat_" + strings.Repeat("b_", 12), "glpat-" + strings.Repeat("c-", 11),
		"AKIA", "gh", "ghp_", "user", "pw", ":", "@", "/", "//", "://", "https", "docker://", "npm:", "localhost", "example.com", "10.0.0.1",
		"sha256:0a1b", "\n", "\n", "\r\n", `\n`, `\t`, `\u0026`, " ", `"`, "'", ",", "=", "x", "-", "_", ".", "é",
	}
	whole := func(b []byte) []byte {
		b = cloudKeyRe.ReplaceAll(b, []byte("${1}[redacted:cloud-key]"))
		return redactPasswords(forgeTokenRe.ReplaceAll(b, []byte("${1}[redacted:forge-token]")))
	}
	rng := rand.New(rand.NewPCG(1, 2))
	changed := 0
	for range 50_000 {
		var text strings.Builder
		for range 1 + rng.IntN(14) {
			text.WriteString(pieces[rng.IntN(len(pieces))])
		}
		got, want := string(redactSecrets([]byte(text.String()))), string(whole([]byte(text.String())))
		if got != want {
			t.Fatalf("%q\ngot  %q\nwant %q", text.String(), got, want)
		}
		if got != text.String() {
			changed++
		}
	}
	if changed < 5_000 {
		t.Fatalf("only %d texts held a credential, so the comparison proves little", changed)
	}
}
