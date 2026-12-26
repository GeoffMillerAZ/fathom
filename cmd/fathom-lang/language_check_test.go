package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const languageReplayReading = "../../docs/bench/readings/library-platform/lp2-191-language-syntax-replay"

// LP2-191 graded check for Kotlin, PHP and Ruby against each language's own
// parser: Kotlin 2.2.20 PSI, PHP 8.4.23 `php -l` and the Prism of Ruby 4.0.10.
// native is that parser's recorded verdict on the same hand-written source, so
// the replay needs no toolchain. Rows where check and native disagree are the
// constructs the reading names.
func TestLanguageSyntaxReplay(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, file, src, native string
		clean                   bool
	}{
		{"kotlin accepted", "a.kt", "class B(val d: Int) {\n    var h = 0\n}\n", "accepted", true},
		{"kotlin broken", "a.kt", "fun f(a: Int) = (a + 1\n", "rejected", false},
		{"kotlin false alarm, actual constructor on its own line", "a.kt", "actual open class B\ninternal actual constructor(val d: Int) {\n}\n", "accepted", false},
		{"kotlin false alarm, call named catch with a type argument", "a.kt", "fun f() {\n    g {\n        h()\n    }\n    catch<Throwable> { e(5) }\n}\n", "accepted", false},
		{"php accepted", "a.php", "<?php\nfunction f(int $a): int {\n    return $a + 1;\n}\n", "accepted", true},
		{"php broken", "a.php", "<?php\nfunction f(int $a): int {\n    return ($a + 1;\n}\n", "rejected", false},
		{"php refused after parsing, empty array element", "a.php", "<?php\n$a = [1,, 2];\n", "other", false},
		{"ruby accepted", "a.rb", "def f(a)\n  \"x #{a}\"\nend\n", "accepted", true},
		{"ruby broken", "a.rb", "def f(a)\n  (a + 1\nend\n", "rejected", false},
		{"ruby miss, invalid regexp literal", "a.rb", "R = %r!(a$!\n", "rejected", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.src), 0o600); err != nil {
				t.Fatal(err)
			}
			out, errText, code := runCmd(t, "check", "-root", root, tc.file)
			if code != 0 || errText != "" {
				t.Fatalf("exit %d: %s", code, errText)
			}
			var report struct{ Files []checkFile }
			if err := json.Unmarshal([]byte(out), &report); err != nil {
				t.Fatal(err)
			}
			got := report.Files[0]
			// LP2-202: Kotlin is a ceiling, so check does not answer for it.
			state := map[string]string{"a.kt": "ceiling", "a.php": "partial", "a.rb": "proven"}[tc.file]
			checked := state != "ceiling"
			if got.Checked != checked || got.CheckState != state || (checked && got.Clean != tc.clean) {
				t.Fatalf("native %s, row: %+v", tc.native, got)
			}
		})
	}
	t.Run("receipt matches reading", checkLanguageReplayReceipt)
}

// The receipt holds three letters a case: original or mutant, the native
// verdict, then check's answer.
func checkLanguageReplayReceipt(t *testing.T) {
	reading, err := os.ReadFile(languageReplayReading + ".md")
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := os.ReadFile(languageReplayReading + "-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var grades struct {
		Dialects map[string][]string `json:"dialects"`
	}
	if err := json.Unmarshal(receipt, &grades); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("Count receipt SHA-256 `%x`", sha256.Sum256(receipt)); !strings.Contains(string(reading), want) {
		t.Errorf("reading lacks %s", want)
	}
	if len(grades.Dialects) != 3 {
		t.Fatalf("dialects: %d", len(grades.Dialects))
	}
	for _, dialect := range []string{"kotlin", "php", "ruby"} {
		n := map[string]int{}
		for _, batch := range grades.Dialects[dialect] {
			for i := 0; i+3 <= len(batch); i += 3 {
				c := batch[i : i+3]
				n[c]++
				if c[1] == 'u' || c[2] == 'u' {
					n["uncovered"]++
				}
			}
		}
		accepted := n["oac"] + n["oad"]
		rejected := n["mrc"] + n["mrd"]
		if accepted < 200 || rejected < 500 {
			t.Errorf("%s: %d accepted originals, %d rejected mutants", dialect, accepted, rejected)
		}
		row := fmt.Sprintf("| %s | %d | %d | %d | %d / %d | %d |", dialect, accepted, n["oad"], n["mad"], n["mrd"], rejected, n["uncovered"])
		if !strings.Contains(string(reading), row) {
			t.Errorf("reading lacks the row %s", row)
		}
	}
}
