package cue_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

func TestCUEFingerprintDoor(t *testing.T) {
	r := newReader(t, cue.Option())
	src := "package demo\nimport \"strings\"\n\n#Rule: int\na: b: [1, 2,] @tag(x)\nz: \"v\\(1+2)\"\nuse: #Rule\n"
	read := extract(t, r, "testdata/config.cue", src)
	if read.Incomplete || read.Dialect != "cue" {
		t.Fatalf("unusable fixture: %+v", read)
	}
	byName := make(map[string]lang.Symbol)
	for _, s := range read.Symbols {
		byName[s.Name] = s
	}
	for name, want := range map[string]string{
		"#Rule": "#Rule: int",
		"a":     "a: b: [1, 2,] @tag(x)",
		"a.b":   "b: [1, 2,] @tag(x)",
		"use":   "use: #Rule",
		"z":     "z: \"v\\(1+2)\"",
	} {
		s := byName[name]
		if s.Node == nil || s.FingerprintWithheld != "" {
			t.Errorf("%s: expected exact fingerprint: %+v", name, s)
			continue
		}
		if got := src[s.Node.StartByte:s.Node.EndByte]; got != want {
			t.Errorf("%s span = %q, want %q", name, got, want)
		}
		for _, value := range []string{s.SignatureFingerprint, s.BodyFingerprint} {
			if !strings.HasPrefix(value, "v1:sha256:") || len(value) != len("v1:sha256:")+64 {
				t.Errorf("%s has invalid region value %q", name, value)
			}
		}
		if s.ContextFingerprint != "" {
			t.Errorf("%s has unexpected additional evidence: %+v", name, s)
		}
	}
	for _, name := range []string{"Testuse", "strings"} {
		s, ok := byName[name]
		if !ok || s.Node != nil || s.BodyFingerprint != "" || s.SignatureFingerprint != "" || s.FingerprintWithheld != "no-exact-node" {
			t.Errorf("%s: expected withheld record: %+v", name, s)
		}
	}
	for i := range read.Symbols {
		s := &read.Symbols[i]
		if s.Kind == "CUEPackage" && s.FingerprintWithheld != "no-exact-node" {
			t.Errorf("package must be withheld: %+v", s)
		}
		s.Node = nil
		s.SignatureFingerprint = ""
		s.BodyFingerprint = ""
		s.FingerprintWithheld = ""
		// the stored answer predates label signatures (TestSignatureIsTheLabel)
		s.Signature = ""
	}
	want, err := os.ReadFile("testdata/fingerprint-before.json")
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	jsonOut := json.NewEncoder(&got)
	jsonOut.SetIndent("", "  ")
	if err := jsonOut.Encode(read); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("door output changed beyond the added fingerprint fields:\n%s", got.Bytes())
	}
}

func TestCUEFingerprintRefusesModuleFile(t *testing.T) {
	r := newReader(t, cue.Option())
	read := extract(t, r, "nested/cue.mod/module.cue", "module: \"example.invalid/demo\"\nlanguage: version: \"v0.16.1\"\n")
	if len(read.Symbols) == 0 || read.Incomplete {
		t.Fatalf("unusable control: %+v", read)
	}
	for _, s := range read.Symbols {
		if s.Node != nil || s.SignatureFingerprint != "" || s.BodyFingerprint != "" || s.FingerprintWithheld != "no-exact-node" {
			t.Errorf("module file symbol must be withheld: %+v", s)
		}
	}
}

func TestCUEFingerprintStreams(t *testing.T) {
	r := newReader(t, cue.Option())
	for _, tc := range []struct {
		name, before, after string
		signature, body     bool
	}{
		{"trailing comma", "n: [1, 2,]\n", "n: [1,2]\n", false, false},
		{"inserted comma", "n: {\n  a: 1\n  b: 2\n}\n", "n: {a: 1, b: 2}\n", false, false},
		{"comment", "n: 1 // A\n", "n: 1 // B\n", false, false},
		{"optional label", "n: 1\n", "n?: 1\n", true, false},
		{"prefix alias", "K=n: 1\n", "L=n: 1\n", true, false},
		{"quoting label", "n: 1\n", "\"n\": 1\n", true, false},
		{"literal spelling", "n: 1\n", "n: 0x1\n", false, true},
		{"interpolation spacing", "n: \"x\\(1+2)y\"\n", "n: \"x\\(1 + 2)y\"\n", false, false},
		{"interpolation text", "n: \"x\\(1+2)y\"\n", "n: \"z\\(1+2)y\"\n", false, true},
		{"attribute", "n: 1 @tag(old)\n", "n: 1 @tag(new)\n", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := func(src string) lang.Symbol {
				for _, s := range extract(t, r, "sample.cue", src).Symbols {
					if s.Name == "n" && s.Node != nil && s.SignatureFingerprint != "" && s.BodyFingerprint != "" {
						return s
					}
				}
				t.Fatalf("no exact field for %q", src)
				return lang.Symbol{}
			}
			a, b := read(tc.before), read(tc.after)
			if (a.SignatureFingerprint != b.SignatureFingerprint) != tc.signature ||
				(a.BodyFingerprint != b.BodyFingerprint) != tc.body {
				t.Errorf("unexpected regions for %q and %q: %+v / %+v", tc.before, tc.after, a, b)
			}
		})
	}
}

func TestCUEFingerprintFileWithholds(t *testing.T) {
	r := newReader(t, cue.Option())
	for _, tc := range []struct{ name, source string }{
		{"carriage return", "ok: 1\r\n"},
		{"byte order mark", "\ufeffok: 1\n"},
		{"experiment", "ok: 1 @experiment(test)\nother: 2\n"},
		{"incomplete", "ok: 1\nother: [\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := extract(t, r, "sample.cue", tc.source)
			if len(read.Symbols) == 0 {
				t.Fatalf("withhold control has no symbols: %+v", read)
			}
			for _, s := range read.Symbols {
				if s.FingerprintWithheld != "no-exact-node" || s.Node != nil ||
					s.BodyFingerprint != "" || s.SignatureFingerprint != "" {
					t.Errorf("missing file-wide withhold: %+v", s)
				}
			}
		})
	}
}
