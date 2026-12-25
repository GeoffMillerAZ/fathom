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

const javaReplayReading = "../../docs/bench/readings/library-platform/lp2-193-java-syntax-replay"

// LP2-193 `check` for Java against javac's parser. javac is the recorded verdict
// of JavacTask.parse of JDK 21.0.13 on the same hand-written source, so the
// replay needs no toolchain. javac keeps no error for a file of annotations with
// no declaration, and check follows it for marker annotations.
func TestJavaSyntaxReplay(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, src, javac string
		clean            bool
	}{
		{"one annotation", "// c\n\n@Che", "accepted", true},
		{"qualified annotation", "/** d */\n@a.b.C", "accepted", true},
		{"two annotations", "@A\n@B\n", "accepted", true},
		{"annotation open argument", "@A(", "rejected", false},
		{"annotation trailing dot", "@a.", "rejected", false},
		{"annotation keyword", "@interface", "rejected", false},
		{"annotation then class keyword", "@A class", "rejected", false},
		{"annotation after package", "package p;\n@A", "rejected", false},
		{"annotation after type", "class X {}\n@A", "rejected", false},
		{"annotation in a body", "class X { @A", "rejected", false},
		{"annotation with an argument, not repaired", "@A(1)", "accepted", false},
		{"varargs annotation", "class X {\n    void f(Object @A ... a) {}\n}\n", "accepted", true},
		{"varargs annotation, broken", "class X {\n    void f(Object @A ... a {}\n}\n", "rejected", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(root, "A.java"), []byte(tc.src), 0o600); err != nil {
				t.Fatal(err)
			}
			out, errText, code := runCmd(t, "check", "-root", root, "A.java")
			if code != 0 || errText != "" {
				t.Fatalf("exit %d: %s", code, errText)
			}
			var report struct{ Files []checkFile }
			if err := json.Unmarshal([]byte(out), &report); err != nil {
				t.Fatal(err)
			}
			got := report.Files[0]
			if !got.Checked || got.Clean != tc.clean {
				t.Fatalf("javac %s, row: %+v", tc.javac, got)
			}
		})
	}
	t.Run("receipt matches reading", checkJavaReplayReceipt)
}

// The receipt holds three letters a case: original or mutant, javac's verdict,
// then check's answer.
func checkJavaReplayReceipt(t *testing.T) {
	reading, err := os.ReadFile(javaReplayReading + ".md")
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := os.ReadFile(javaReplayReading + "-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var grades struct {
		Dialects map[string][]string `json:"dialects"`
	}
	if err := json.Unmarshal(receipt, &grades); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(grades.Dialects["java"], "")
	n := map[string]int{}
	for i := 0; i+3 <= len(all); i += 3 {
		c := all[i : i+3]
		n[c]++
		if c[1] == 'u' || c[2] == 'u' {
			n["uncovered"]++
		}
	}
	accepted, rejected := n["oac"]+n["oad"], n["mrc"]+n["mrd"]
	met := accepted >= 200 && rejected >= 500 && n["oad"] == 0 && n["mad"] == 0 &&
		n["uncovered"] == 0 && n["mrd"]*10 >= rejected*9
	verdict := "LP2-193 verdict: MISS\n"
	if met {
		verdict = "LP2-193 verdict: PASS\n"
	}
	if !strings.HasPrefix(string(reading), verdict) {
		t.Errorf("first line is not %q", verdict)
	}
	for _, want := range []string{
		fmt.Sprintf("| java | %d | %d | %d | %d / %d | %d |", accepted, n["oad"], n["mad"], n["mrd"], rejected, n["uncovered"]),
		fmt.Sprintf("Count receipt SHA-256 `%x`", sha256.Sum256(receipt)),
	} {
		if !strings.Contains(string(reading), want) {
			t.Errorf("reading lacks %s", want)
		}
	}
}
