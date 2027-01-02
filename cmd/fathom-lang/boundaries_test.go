package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const boundaryTestRules = `{"schema_version":1,"rules":[{"id":"no-network","from":["app/**/*.go"],"deny":["go:net/http/**"],"reason":"Keep the application offline."}]}`

func TestBoundariesCommand(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/example\n")
	write(t, root, "app/app.go", "package app\nimport _ \"net/http\"\n")
	write(t, root, "app/okay/okay.go", "package okay\n")
	write(t, root, "app/unsure/unsure.go", "package unsure\nimport _ \"example.com/example/missing\"\n")
	write(t, root, "outside.go", "package outside\nimport _ \"net/http\"\n")
	write(t, root, "rules.json", boundaryTestRules)
	write(t, root, "invalid.json", `{"schema_version":1,"rules":[]}`)
	if err := os.Symlink(filepath.Join(root, "outside.go"), filepath.Join(root, "app", "link")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		args   []string
		exit   int
		stdout string
		stderr string
	}{
		{"help", []string{"--help"}, 0, "fathom-lang boundaries", ""},
		{"missing flag", nil, 2, "", "rules"},
		{"invalid flag", []string{"-bad=" + root}, 2, "", "flags"},
		{"bad rules", []string{"--rules", filepath.Join(root, "invalid.json")}, 2, "", "invalid"},
		{"missing rule file", []string{"--rules", filepath.Join(root, "missing.json")}, 1, "", "cannot open"},
		{"missing root", []string{"--root", filepath.Join(root, "not-a-root"), "--rules", filepath.Join(root, "rules.json")}, 1, "", "cannot open"},
		{"escape", []string{"--rules", filepath.Join(root, "rules.json"), "../outside.go"}, 2, "", "path"},
		{"absolute", []string{"--rules", filepath.Join(root, "rules.json"), filepath.Join(root, "outside.go")}, 2, "", "path"},
		{"duplicate", []string{"--rules", filepath.Join(root, "rules.json"), "app/app.go", "app/app.go"}, 2, "", "duplicate"},
		{"unreadable", []string{"--rules", filepath.Join(root, "rules.json"), "app/absent.go"}, 1, "unverified", "could not be read"},
		{"symlink", []string{"--rules", filepath.Join(root, "rules.json"), "app/link/escaped.go"}, 1, "unverified", "could not be read"},
		{"clean", []string{"--rules", filepath.Join(root, "rules.json"), "app/okay/okay.go", "outside.go"}, 0, "clean", ""},
		{"unverified", []string{"--rules", filepath.Join(root, "rules.json"), "app/unsure/unsure.go"}, 0, "unverified", "unverified"},
		{"strict", []string{"--rules", filepath.Join(root, "rules.json"), "--strict", "app/unsure/unsure.go"}, 1, "unverified", "unverified"},
		{"empty scope", []string{"--rules", filepath.Join(root, "rules.json"), "--strict", "outside.go"}, 1, "unverified", "no governed files"},
		{"default scope", []string{"--rules", filepath.Join(root, "rules.json")}, 1, "violated", "go:net/http"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"boundaries", "--root", root}, tc.args...)
			out, errw, code := runBoundariesTest(t, args)
			if code != tc.exit || !strings.Contains(out, tc.stdout) || !strings.Contains(errw, tc.stderr) ||
				(tc.stdout == "" && out != "") || (tc.stderr == "" && errw != "") || strings.Contains(out+errw, root) {
				t.Fatalf("exit %d; stdout=%q stderr=%q", code, out, errw)
			}
			if strings.HasPrefix(out, "{") && !json.Valid([]byte(out)) {
				t.Fatalf("stdout is not one JSON document: %q", out)
			}
		})
	}
}

func TestBoundariesJSONGolden(t *testing.T) {
	var priorOut, priorErr string
	for i := range 2 {
		root := t.TempDir()
		write(t, root, "go.mod", "module example.com/example\n")
		write(t, root, "app/app.go", "package app\nimport _ \"net/http\"\n")
		write(t, root, "app/okay/okay.go", "package okay\n")
		write(t, root, "rules.json", boundaryTestRules)
		paths := []string{"app/okay/okay.go", "app/app.go"}
		if i == 1 {
			paths[0], paths[1] = paths[1], paths[0]
		}
		args := append([]string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json")}, paths...)
		out, errw, code := runBoundariesTest(t, args)
		if code != 1 || strings.Contains(out+errw, root) {
			t.Fatalf("exit %d, stdout=%q stderr=%q", code, out, errw)
		}
		wantFindings := "no-network: violated app/app.go:2 -> go:net/http\n"
		if errw != wantFindings {
			t.Fatalf("findings: %q", errw)
		}
		if i == 0 {
			priorOut, priorErr = out, errw
			checkGolden(t, "boundaries.json", []byte(out))
		} else if priorOut != out || priorErr != errw {
			t.Fatal("output changed across roots and input order")
		}
	}
}

func runBoundariesTest(t *testing.T, args []string) (string, string, int) {
	t.Helper()
	var out, errw bytes.Buffer
	code := run(t.Context(), args, strings.NewReader(""), &out, &errw)
	return out.String(), errw.String(), code
}

func TestBoundariesCanceledRead(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/example\n")
	write(t, root, "app/okay.go", "package okay\n")
	write(t, root, "rules.json", boundaryTestRules)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, errw bytes.Buffer
	args := []string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json"), "app/okay.go"}
	code := run(ctx, args, strings.NewReader(""), &out, &errw)
	if code != 1 || !strings.Contains(out.String(), `"matched_files": 1`) ||
		!strings.Contains(errw.String(), "unverified app/okay.go\n") {
		t.Fatalf("canceled scope: exit %d; stdout=%q stderr=%q", code, &out, &errw)
	}
}

func TestBoundariesOutputError(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/example\n")
	write(t, root, "app/okay.go", "package okay\n")
	write(t, root, "rules.json", boundaryTestRules)
	var errw bytes.Buffer
	code := run(t.Context(), []string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json")}, strings.NewReader(""),
		boundaryBrokenWriter{}, &errw)
	if code != 1 || !strings.Contains(errw.String(), "cannot write") {
		t.Fatalf("exit %d, stderr=%q", code, errw.String())
	}
}

type boundaryBrokenWriter struct{}

func (boundaryBrokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// A21: discovery must not drop a governed file whose name is outside the
// dependency path class. src/café.ts imports a denied file; with no PATH
// arguments the verdict must not be clean.
func TestBoundariesDiscoveryKeepsGovernedNonASCIINames(t *testing.T) {
	const rules = `{"schema_version":1,"rules":[{"id":"no-secret","from":["src/**"],"deny":["src/secret/**"],"reason":"Keep secrets out."}]}`
	for _, name := range []string{"src/café.ts", "src/it's.ts"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "rules.json", rules)
			write(t, root, "src/secret/key.ts", "")
			write(t, root, "src/ok.ts", "")
			write(t, root, name, "import \"./secret/key\";\n")
			out, errw, code := runBoundariesTest(t, []string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json")})
			if code != 0 || !strings.Contains(out, `"verdict": "unverified"`) || errw != "no-secret: unverified *** (1 file named outside the path grammar, not read)\n" {
				t.Fatalf("a governed file was dropped: exit %d; stdout=%q stderr=%q", code, out, errw)
			}
		})
	}
}

// A21 round 2: an unsafe name must not be matched against rule globs at all.
// The rule selects src/é.ts by its real name through a negated class, but a
// probe that maps é to '_' would not match, and the rule would read clean.
func TestBoundariesDiscoveryNeverGlobsUnsafeNames(t *testing.T) {
	for name, from := range map[string]string{"negated class": "src/[^_]*.ts", "range covering underscore": "src/[+-~]*.ts"} {
		t.Run(name, func(t *testing.T) {
			rules := `{"schema_version":1,"rules":[{"id":"no-secret","from":["` + from + `"],"deny":["src/secret/**"],"reason":"Keep secrets out."}]}`
			root := t.TempDir()
			write(t, root, "rules.json", rules)
			write(t, root, "src/secret/key.ts", "")
			write(t, root, "src/ok.ts", "")
			write(t, root, "src/é.ts", "import \"./secret/key\";\n")
			out, errw, code := runBoundariesTest(t, []string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json")})
			if code != 0 || !strings.Contains(out, `"verdict": "unverified"`) ||
				errw != "no-secret: unverified *** (1 file named outside the path grammar, not read)\n" {
				t.Fatalf("an unsafe name was globbed: exit %d; stdout=%q stderr=%q", code, out, errw)
			}
		})
	}
}

// Issue 354: an unsafe-named symlink is kept unread like an unsafe-named
// regular file. Under a safe name the link would be read and governed, so
// dropping it would let the rule read clean while the link's target imports a
// denied file.
func TestBoundariesDiscoveryKeepsUnsafeNamedSymlinks(t *testing.T) {
	const rules = `{"schema_version":1,"rules":[{"id":"no-secret","from":["src/**"],"deny":["src/secret/**"],"reason":"Keep secrets out."}]}`
	root := t.TempDir()
	write(t, root, "rules.json", rules)
	write(t, root, "src/secret/key.ts", "")
	write(t, root, "src/ok.ts", "")
	write(t, root, "other/bad.ts", "import \"../src/secret/key\";\n")
	if err := os.Symlink(filepath.Join("..", "other", "bad.ts"), filepath.Join(root, "src", "é.ts")); err != nil {
		t.Fatal(err)
	}
	out, errw, code := runBoundariesTest(t, []string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json")})
	if code != 0 || !strings.Contains(out, `"verdict": "unverified"`) ||
		errw != "no-secret: unverified *** (1 file named outside the path grammar, not read)\n" {
		t.Fatalf("an unsafe-named symlink was dropped: exit %d; stdout=%q stderr=%q", code, out, errw)
	}
}

// Issue 354: an unsafe-named file does not hide a readable violation. The
// rule reads violated, not unverified, and still names the unread file.
func TestBoundariesDiscoveryUnsafeNameKeepsReadableViolation(t *testing.T) {
	const rules = `{"schema_version":1,"rules":[{"id":"no-secret","from":["src/**"],"deny":["src/secret/**"],"reason":"Keep secrets out."}]}`
	root := t.TempDir()
	write(t, root, "rules.json", rules)
	write(t, root, "src/secret/key.ts", "")
	write(t, root, "src/bad.ts", "import \"./secret/key\";\n")
	write(t, root, "src/é.ts", "")
	out, errw, code := runBoundariesTest(t, []string{"boundaries", "--root", root, "--rules", filepath.Join(root, "rules.json")})
	if code != 1 || !strings.Contains(out, `"verdict": "violated"`) ||
		!strings.Contains(errw, "no-secret: violated src/bad.ts:1 -> src/secret/key.ts\n") ||
		!strings.Contains(errw, "no-secret: unverified *** (1 file named outside the path grammar, not read)\n") {
		t.Fatalf("a readable violation was not reported: exit %d; stdout=%q stderr=%q", code, out, errw)
	}
}

func TestBoundariesSARIFRuleIdentity(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	write(t, root, "go.mod", "module example.com/example\n")
	write(t, root, "app/okay.go", "package okay\n")
	write(t, outside, "a.json", boundaryTestRules)
	write(t, outside, "copy.json", boundaryTestRules)
	write(t, outside, "changed.json", strings.Replace(boundaryTestRules, "net/http", "net/smtp", 1))
	read := func(name string, canceled bool) *provenance {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		wantCode := 0
		if canceled {
			cancel()
			wantCode = 1
		}
		var out, errw bytes.Buffer
		args := []string{"boundaries", "-sarif", "-root", root, "-rules", filepath.Join(outside, name), "app/okay.go"}
		code := run(ctx, args, strings.NewReader(""), &out, &errw)
		var doc struct {
			Runs []struct {
				Properties struct{ Provenance *provenance }
				Results    []json.RawMessage
			}
		}
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil || code != wantCode || len(doc.Runs) != 1 ||
			doc.Runs[0].Properties.Provenance == nil || strings.Contains(out.String(), outside) {
			t.Fatalf("%s: exit %d, SARIF error %v, stderr %q", name, code, err, &errw)
		}
		header := doc.Runs[0].Properties.Provenance
		if canceled && (len(doc.Runs[0].Results) == 0 || len(header.Trees) != 1 || header.Trees[0].Unknown == "" || header.Trees[0].Inputs != nil) {
			t.Fatalf("interrupted read lost its findings or claimed a tree: %+v", header)
		}
		return header
	}
	a, same, changed := read("a.json", false), read("copy.json", false), read("changed.json", false)
	if a.ReaderIdentity.OptionsDigest == "" || a.ReaderIdentity.OptionsDigest != same.ReaderIdentity.OptionsDigest ||
		a.ReaderIdentity.OptionsDigest == changed.ReaderIdentity.OptionsDigest {
		t.Error("boundary options digest must follow rule bytes independently of their location")
	}
	if a.Trees[0].TreeDigest == "" || a.Trees[0].TreeDigest != changed.Trees[0].TreeDigest {
		t.Error("an external rule change must not change the input tree")
	}
	if partial := read("a.json", true); partial.ReaderIdentity.OptionsDigest != a.ReaderIdentity.OptionsDigest {
		t.Error("cancellation lost the rule identity")
	}
}
