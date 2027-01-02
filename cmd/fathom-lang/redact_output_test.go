package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each shape is marked, and what only looks near one is written as it was. Seeds are built at run time.
func TestSeededSecretsRedaction(t *testing.T) {
	key, token := "AK"+"IA"+"ABCDEFGHIJKLMNOP", "gh"+"p_"+noise("redact", 36)
	for in, want := range map[string]string{
		`"a": "x\n` + key + `"`:                   `"a": "x\n[redacted:cloud-key]"`,
		"org/action@" + token:                     "org/action@[redacted:forge-token]",
		`"https://u:p\u0026w@example.test/a"`:     `"https://u:[redacted:url-password]@example.test/a"`,
		"docker://u:pw@registry.example.test/img": "docker://u:[redacted:url-password]@registry.example.test/img",
		"oci://u:pw@registry.example.test/chart":  "oci://u:[redacted:url-password]@registry.example.test/chart",
		"image: u:pw@registry.example.test/app:1": "image: u:[redacted:url-password]@registry.example.test/app:1",
	} {
		if got := string(redactSecrets([]byte(in))); got != want {
			t.Errorf("redacted %q, want %q", got, want)
		}
	}
	for _, in := range []string{
		"actions/checkout@0123456789abcdef0123456789abcdef01234567", "npm:lodash@4.17.21", `"npm:@scope/pkg@1.0.0"`,
		"docker://alpine:3.19@sha256:0123456789abcdef", "ssh://git@example.test/o/r.git", "https://example.test:8080/a@b",
		"alpine:3.19@sha256:0123456789abcdef", "mailto:dev@example.test", "pkg:npm/%40scope/a@1.0.0",
	} {
		if got := redactSecrets([]byte(in)); !bytes.Equal(got, []byte(in)) {
			t.Errorf("changed %q to %q", in, got)
		}
	}
	var out bytes.Buffer
	w := &redactingWriter{w: &out}
	for _, part := range []string{"a " + key[:7], key[7:] + "\nb ", token} {
		if _, err := w.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	w.flush()
	if got, want := out.String(), "a [redacted:cloud-key]\nb [redacted:forge-token]"; got != want {
		t.Errorf("split writes read %q, want %q", got, want)
	}
}

// A path or a flag value that reads like an internal flag leaves the rule on.
func TestSeededSecretsRedactionStaysOn(t *testing.T) {
	token := "gh" + "p_" + noise("stays", 36)
	t.Chdir(t.TempDir())
	for _, dir := range []string{"archive", "supervised-child"} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM "+token+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, errw, code := runCmd(t, "facts", "-values", "-root", dir)
		if code != 0 || strings.Contains(out+errw, token) || !strings.Contains(out, "[redacted:forge-token]") {
			t.Errorf("facts -root %s: exit %d: %s%s", dir, code, out, errw)
		}
	}
}

func TestSeededSecretsRollupScope(t *testing.T) {
	const scoped = `"ext:npm:@example.test/pkg"`
	for _, in := range []string{
		`"ext:sentinel@example.test/pkg"`,
		`"ext:npm:sentinel@example.test/pkg"`,
		`"https://ext:sentinel@example.test/pkg"`,
		`"ext:npm:@example.test/pkg/https://u:sentinel@example.test/file"`,
	} {
		got := string(redactSecrets([]byte(scoped + ", " + in)))
		if !strings.HasPrefix(got, scoped+", ") || strings.Contains(got, "sentinel") || !strings.Contains(got, "[redacted:url-password]") {
			t.Errorf("package and adjacent password got %s", got)
		}
	}
}

func TestRollupScopedIDInJSON(t *testing.T) {
	const id = `"ext:npm:@socket.io/redis-adapter"`
	const input = `{` + id + `:[` + id + `],"to":` + id + `,"other":"ext:sentinel@example.test/pkg"}`
	const want = `{` + id + `:[` + id + `],"to":` + id + `,"other":"ext:[redacted:url-password]@example.test/pkg"}`
	if got := string(redactSecrets([]byte(input))); got != want {
		t.Errorf("scoped id or password changed unexpectedly: %s", got)
	}
}
