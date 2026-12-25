package view

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type yamlOracle struct {
	Path, Error string
	Keys        [][]any
}

func yamlRows(syms []lang.Symbol) []string {
	rows := []string{}
	for _, s := range syms {
		rows = append(rows, fmt.Sprintf("%s %d %d", s.Name, s.Line, s.EndLine))
	}
	slices.Sort(rows)
	return rows
}

func oracleRows(keys [][]any) []string {
	rows := []string{}
	for _, k := range keys {
		rows = append(rows, fmt.Sprintf("%s %v %v", k[0], k[1], k[2]))
	}
	slices.Sort(rows)
	return rows
}

// TestPlainYAMLKeyPathsAgreeWithLibyaml replays what libyaml (calibration/oracles/lang-library/lp2-176/oracle.rb)
// reads from each fixture: the same key paths on the same first and last lines.
func TestPlainYAMLKeyPathsAgreeWithLibyaml(t *testing.T) {
	record, err := os.ReadFile("testdata/yamlkeys/libyaml.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	graded := 0
	for _, line := range strings.Split(strings.TrimSpace(string(record)), "\n") {
		var want yamlOracle
		if err := json.Unmarshal([]byte(line), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join("testdata/yamlkeys", want.Path))
		if err != nil {
			t.Fatal(err)
		}
		syms, reason := yamlKeySymbols(src)
		if reason != "" {
			t.Fatalf("%s: %s", want.Path, reason)
		}
		got, exp := yamlRows(syms), oracleRows(want.Keys)
		graded += len(exp)
		if !slices.Equal(got, exp) {
			t.Errorf("%s:\n got %q\nwant %q", want.Path, got, exp)
		}
	}
	if graded < 30 {
		t.Errorf("graded %d key paths, want at least 30", graded)
	}
}

func TestPlainYAMLRefusals(t *testing.T) {
	var over strings.Builder
	for i := range maxYAMLKeys + 1 {
		fmt.Fprintf(&over, "k%d: 1\n", i)
	}
	for _, c := range []struct{ src, reason string }{
		{"a: &x 1\nb: *x\n", YAMLAlias},
		{"a: &x {c: 1}\nb:\n  <<: *x\n", YAMLMergeKey},
		{"a: 1\nb: [\n", YAMLParseError},
		{"a: 1\n---\n\tb: 2\n", YAMLParseError},
		{"a: '{{ .Values.x }}'\n", YAMLTemplate},
		{"{% if x %}\na: 1\n", YAMLTemplate},
		{"? [a, b]\n: 1\n", YAMLComplexKey},
		{"a: \xff\n", YAMLEncoding},
		{over.String(), YAMLKeyCap},
	} {
		in := lang.Result{Skipped: lang.SkipUnclassified}
		got, reason := PlainYAML(context.Background(), in, []byte(c.src))
		if reason != c.reason || got.Skipped != lang.SkipUnclassified || len(got.Symbols) != 0 {
			t.Errorf("%.30q: reason %q, skipped %q, %d symbols, want %q", c.src, reason, got.Skipped, len(got.Symbols), c.reason)
		}
	}
}

func TestPlainYAMLAtAnswersTheKeyPath(t *testing.T) {
	in := lang.Result{Skipped: lang.SkipUnclassified}
	src := "server:\n  tls:\n    enabled: true\njobs:\n- name: a\n- name: b\n- name: c\n\"u:pw@example.com\": 1\n"
	got, reason := PlainYAML(context.Background(), in, []byte(src))
	if reason != "" || got.Skipped != "" {
		t.Fatalf("reason %q, skipped %q", reason, got.Skipped)
	}
	ix := NewIndex(got)
	for line, want := range map[int]string{3: "server.tls.enabled", 7: "jobs[2].name"} {
		if s, st := ix.Enclosing(line); st != StatusFound || s.Name != want {
			t.Errorf("line %d: %q %s, want %q", line, s.Name, st, want)
		}
	}
	for _, s := range got.Symbols {
		if strings.Contains(s.Name+s.Key, "pw@") || s.Signature != "" {
			t.Errorf("symbol keeps text it must withhold: %q", s.Name)
		}
	}
}

func TestPlainYAMLCandidate(t *testing.T) {
	skipped := lang.Result{Skipped: lang.SkipUnclassified}
	for p, want := range map[string]bool{"a.yml": true, "d/a.YAML": true, "a.json": false, "yaml": false} {
		if got := PlainYAMLCandidate(p, skipped); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
	if PlainYAMLCandidate("a.yml", lang.Result{}) {
		t.Error("a claimed file is a candidate")
	}
}
