package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDiagnosticsAndStrictExit(t *testing.T) {
	root := t.TempDir()
	inputs := map[string]string{
		"clean.go": "package p\nfunc OK() {}\n",
		"bad.go":   "package p\nfunc canaryFileText( {\n",
		"bad.json": "{\n  \"data\": ]\n}\n",
	}
	for name, content := range inputs {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"check", "-root", root, "clean.go", "bad.go", "bad.json"}
	out, stderr, code := runCmd(t, args...)
	if code != 0 || stderr != "" {
		t.Fatalf("check exit %d: %s", code, stderr)
	}
	var report struct {
		SchemaVersion int `json:"schema_version"`
		Files         []struct {
			Path      string
			Dialect   string
			Clean     bool
			Count     int `json:"syntax_error_count"`
			Positions []struct {
				Line, Column, EndLine int
				Kind, Expected        string
			} `json:"syntax_errors"`
		}
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.SchemaVersion != 1 || len(report.Files) != 3 {
		t.Fatalf("unexpected check report: %s", out)
	}
	if !report.Files[0].Clean || report.Files[0].Count != 0 || report.Files[0].Positions == nil {
		t.Fatalf("clean control: %+v", report.Files[0])
	}
	for _, file := range report.Files[1:] {
		if file.Clean || file.Count < 1 || len(file.Positions) < 1 ||
			file.Positions[0].Line != 2 || file.Positions[0].Column < 1 ||
			file.Positions[0].Kind != "error" || file.Positions[0].Expected != "" {
			t.Fatalf("malformed control: %+v", file)
		}
	}
	if strings.Contains(out, "canaryFileText") {
		t.Fatalf("check disclosed source text")
	}
	strict, _, code := runCmd(t, append([]string{"check", "-strict"}, args[1:]...)...)
	if code != 1 || strict != out {
		t.Fatalf("strict check exit %d or changed report: %s", code, strict)
	}
}

func TestCheckJSONGolden(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "clean.go"), []byte("package p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "broken.json"), []byte("{\n  \"x\": ]\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out, _, code := runCmd(t, "check", "-root", root, "clean.go", "broken.json", "missing.go")
	if code != 1 {
		t.Fatalf("unreadable check exit %d: %s", code, out)
	}
	checkGolden(t, "check.json", []byte(strings.ReplaceAll(out, filepath.ToSlash(root), "<root>")))
}

func TestCheckUnobservedAndCapped(t *testing.T) {
	root := t.TempDir()
	paths := map[string]string{
		"CMakeLists.txt": "add_executable(tool main.c)\n",
		"many.go":        "package p\n" + strings.Repeat("var _ = 1\n@\n", 70),
		"one.rs":         "fn f() { let x = 1 }\n",
	}
	for path, src := range paths {
		if err := os.WriteFile(filepath.Join(root, path), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "check", "-strict", "-root", root, "CMakeLists.txt", "many.go", "one.rs")
	if code != 1 || stderr != "" {
		t.Fatalf("strict check exit %d: %s", code, stderr)
	}
	var report struct{ Files []checkFile }
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	unobserved, capped, tree := report.Files[0], report.Files[1], report.Files[2]
	if unobserved.Clean || !unobserved.Incomplete || unobserved.SyntaxErrorCount != 0 ||
		unobserved.Checked || unobserved.CheckState != "ceiling" || !unobserved.Advisory {
		t.Fatalf("unobserved check: %+v", unobserved)
	}
	if capped.Clean || capped.SyntaxErrorCount <= 50 || len(capped.SyntaxErrors) != 50 {
		t.Fatalf("capped check: %+v", capped)
	}
	if tree.Clean || tree.SyntaxErrorCount < 1 || tree.SyntaxErrors[0].Line < 1 {
		t.Fatalf("tree-sitter check: %+v", tree)
	}
}

func TestCheckUnmeasuredRingOneSyntax(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct{ path, dialect, clean, malformed string }{
		{"unit.c", "c", "int f(void) { return 1; }\n", "int f(void) { return 1;\n"},
		{"unit.cpp", "cpp", "int f() { return 1; }\n", "int f() { return 1;\n"},
		{"unit.rs", "rust", "fn f() { let x = 1; }\n", "fn f() { let x = 1 }\n"},
	} {
		t.Run(tc.dialect, func(t *testing.T) {
			for _, input := range []struct {
				source string
				clean  bool
			}{{tc.clean, true}, {tc.malformed, false}} {
				if err := os.WriteFile(filepath.Join(root, tc.path), []byte(input.source), 0600); err != nil {
					t.Fatal(err)
				}
				out, errText, code := runCmd(t, "check", "-root", root, tc.path)
				if code != 0 || errText != "" {
					t.Fatalf("exit %d: %s", code, errText)
				}
				var report struct{ Files []checkFile }
				if err := json.Unmarshal([]byte(out), &report); err != nil {
					t.Fatal(err)
				}
				got := report.Files[0]
				if got.Clean != input.clean || got.Dialect != tc.dialect || (got.SyntaxErrorCount == 0) != input.clean {
					t.Fatalf("verdict: %+v", got)
				}
				if tc.dialect == "rust" && !input.clean {
					p := got.SyntaxErrors[0]
					if p.Line != 1 || p.Column != 19 || p.EndLine != 1 || p.Kind != "missing" || p.Expected != ";" {
						t.Fatalf("missing token: %+v", p)
					}
				}
			}
		})
	}
}

func TestCheckDiscoversAuthoredHelmChartContext(t *testing.T) {
	root := t.TempDir()
	template := "chart/templates/manifest.yaml"
	const special = "chart/templates/values.yaml"
	const values = "chart/values.yaml"
	files := map[string]string{
		"chart/Chart.yaml": "apiVersion: v2\nname: chart\nversion: 0.1.0\n",
		template:           "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sample}\n# {{ .Release.Name\n",
		special:            "mode: safe\n# {{ .Release.Name\n",
		values:             "mode: safe\n",
	}
	for name, source := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "check", "-strict", "-root", root, template, special, values)
	var report struct{ Files []checkFile }
	err := json.Unmarshal([]byte(out), &report)
	if code != 0 || stderr != "" || err != nil || len(report.Files) != 3 {
		t.Fatalf("chart syntax read exited %d: %s %s (%v)", code, out, stderr, err)
	}
	for _, f := range report.Files[:2] {
		if f.Dialect != "helm" || f.Checked || f.Clean || !f.Incomplete || !f.Advisory {
			t.Errorf("authored template was treated as decoded YAML: %+v", f)
		}
	}
	if f := report.Files[2]; f.Dialect != "helm" || !f.Checked || !f.Clean || f.Incomplete || f.Advisory {
		t.Errorf("ordinary values file lost its YAML syntax check: %+v", f)
	}
}

func TestCheckChartTemplateContextAcrossRoutesAndPaths(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	other := filepath.Join(parent, "other")
	if err := os.MkdirAll(other, 0755); err != nil {
		t.Fatal(err)
	}
	const compose = "services:\n  web:\n    image: alpine:3\n"
	files := map[string]string{
		"chart/Chart.yaml":               "apiVersion: v2\nname: fixture\nversion: 0.1.0\n",
		"chart/templates/compose.yaml":   compose + "# {{ .Release.Name\n",
		"chart/templates/values.yaml":    "mode: [\n# {{ .Release.Name\n",
		"chart/compose.yaml":             compose,
		"neighbor/templates/values.yaml": "mode: safe\n",
	}
	for name, source := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(t *testing.T, root string, args ...string) (string, []checkFile) {
		t.Helper()
		args = append([]string{"check", "-strict", "-root", root}, args...)
		out, stderr, code := runCmd(t, args...)
		var report struct{ Files []checkFile }
		if err := json.Unmarshal([]byte(out), &report); code != 0 || stderr != "" || err != nil || len(report.Files) != len(args)-4 {
			t.Fatalf("chart syntax exited %d: %s %s (%v)", code, out, stderr, err)
		}
		return out, report.Files
	}
	names := []string{"chart/templates/compose.yaml", "chart/templates/values.yaml",
		"chart/compose.yaml", "neighbor/templates/values.yaml"}
	baseline, filesRead := read(t, root, names...)
	for _, row := range filesRead[:2] {
		if row.Checked || row.Clean || !row.Incomplete || !row.Advisory || row.SyntaxErrorCount != 0 {
			t.Errorf("read a chart template as ordinary YAML: %+v", row)
		}
	}
	for _, row := range filesRead[2:] {
		if !row.Checked || !row.Clean || row.Incomplete || row.Advisory {
			t.Errorf("lost an ordinary YAML check: %+v", row)
		}
	}
	if filesRead[0].Dialect != "docker-compose" || filesRead[2].Dialect != "docker-compose" {
		t.Errorf("changed the Compose route: %+v", filesRead)
	}
	for _, prefix := range []string{root, filepath.Join("..", filepath.Base(root))} {
		var spellings []string
		for _, name := range names {
			spellings = append(spellings, filepath.Join(prefix, filepath.FromSlash(name)))
		}
		if got, _ := read(t, root, spellings...); got != baseline {
			t.Errorf("canonical paths differ for %q:\n%s\nwant:\n%s", prefix, got, baseline)
		}
	}
	absolute := filepath.Join(root, filepath.FromSlash(names[0]))
	if err := os.Symlink(absolute, filepath.Join(root, "alias.yaml")); err != nil {
		t.Fatal(err)
	}
	want, _ := read(t, root, names[0])
	if got, _ := read(t, root, "alias.yaml"); got != want {
		t.Errorf("in-root alias differs: %s, want %s", got, want)
	}
	aliasedRoot := filepath.Join(other, "root-alias")
	if err := os.Symlink(root, aliasedRoot); err != nil {
		t.Fatal(err)
	}
	rootSpellings := []string{names[0], filepath.Join("..", "root-alias", names[0]), absolute}
	for _, spelling := range rootSpellings {
		if got, _ := read(t, aliasedRoot, spelling); got != want {
			t.Errorf("aliased root changed the check for %q: %s, want %s", spelling, got, want)
		}
	}
	if err := os.Symlink(absolute, filepath.Join(other, "escape.yaml")); err != nil {
		t.Fatal(err)
	}
	outsideAbsolute, outside := read(t, other, absolute)
	for _, alias := range []string{filepath.Join("..", "root", names[0]), "escape.yaml"} {
		if got, _ := read(t, other, alias); got != outsideAbsolute {
			t.Errorf("outside alias differs for %q: %s, want %s", alias, got, outsideAbsolute)
		}
	}
	for _, row := range outside {
		if row.Checked || row.Clean || !row.Incomplete || !row.Advisory || row.CheckState != "unobserved" ||
			row.Reason != "outside-root" || row.SyntaxErrorCount != 0 || len(row.SyntaxErrors) != 0 {
			t.Errorf("outside-root input acquired a syntax verdict: %+v", row)
		}
	}
	goFile := filepath.Join(other, "main.go")
	if err := os.WriteFile(goFile, []byte("package outside\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, mixed := read(t, other, absolute, "main.go")
	if row := mixed[1]; !row.Checked || !row.Clean || row.Dialect != "go" {
		t.Errorf("mixed file-only check lost its observation: %+v", row)
	}
	fileOnly := filepath.Join(root, "external.go")
	if err := os.WriteFile(fileOnly, []byte("package outside\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, single := read(t, other, fileOnly)
	if row := single[0]; !row.Checked || !row.Clean || row.Dialect != "go" {
		t.Errorf("outside-root file-only check lost its observation: %+v", row)
	}

}

func TestCheckKeepsUncappedGoDiagnosticCount(t *testing.T) {
	root := t.TempDir()
	src := "package p\n" + strings.Repeat("var = 0\n", 64)
	if err := os.WriteFile(filepath.Join(root, "many.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runCmd(t, "check", "-root", root, "many.go")
	var report struct{ Files []checkFile }
	if err := json.Unmarshal([]byte(out), &report); err != nil || stderr != "" || code != 0 || len(report.Files) != 1 {
		t.Fatalf("diagnostic count exit %d: %s %s (%v)", code, out, stderr, err)
	}
	row := report.Files[0]
	if row.SyntaxErrorCount != 128 || len(row.SyntaxErrors) != 50 || !row.Checked || row.Clean {
		t.Fatalf("diagnostic cap: %+v", row)
	}
	for i, site := range row.SyntaxErrors {
		line, column := 2+i/2, 5+2*(i%2)
		if site.Line != line || site.Column != column || site.EndLine != line ||
			site.Kind != "error" || site.Expected != "" {
			t.Errorf("diagnostic %d: %+v", i, site)
		}
	}
}

func TestCheckJSONCUnterminatedBlockComment(t *testing.T) {
	root := t.TempDir()
	const valid = `{
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
  "contentVersion": "1.0.0.0",
  "resources": [],
  /* admitted comment */
}` + "\n"
	for path, src := range map[string]string{"valid.json": valid, "unclosed.json": valid + "/* comment-canary"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "check", "-strict", "-root", root, "valid.json", "unclosed.json")
	var report struct{ Files []checkFile }
	err := json.Unmarshal([]byte(out), &report)
	if code != 0 || stderr != "" || err != nil || len(report.Files) != 2 ||
		report.Files[0].Dialect != "arm-templates" || !report.Files[0].Clean ||
		report.Files[1].Dialect != "arm-templates" || report.Files[1].Clean ||
		!report.Files[1].Checked || !report.Files[1].Advisory || report.Files[1].CheckState != "unmeasured" ||
		report.Files[1].SyntaxErrorCount != 1 || report.Files[1].SyntaxErrors[0].Line != 7 ||
		strings.Contains(out, "comment-canary") {
		t.Fatalf("JSONC comment syntax was lost, code=%d: %s %s (%v)", code, out, stderr, err)
	}
}

func TestCheckWithheldGrammarIsAdvisory(t *testing.T) {
	root := t.TempDir()
	for path, src := range map[string]string{
		"Dockerfile": "FROM alpine\nRUN [\"unterminated\n",
		"bad.ts":     "export const broken: = ;\n",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "check", "-root", root, "-strict", "Dockerfile", "bad.ts")
	var report struct{ Files []checkFile }
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 || stderr != "" || len(report.Files) != 2 {
		t.Fatalf("withheld grammar exited %d: %s %s (%v)", code, out, stderr, err)
	}
	for _, f := range report.Files {
		if f.Checked || f.CheckState != "ceiling" || f.Reason != "grammar-false-alarms" || f.Clean ||
			!f.Advisory || f.SyntaxErrorCount != 0 || len(f.SyntaxErrors) != 0 {
			t.Errorf("withheld verdict: %+v", f)
		}
	}
	observed, stderr, code := runCmd(t, "extract", "-root", root, "Dockerfile", "bad.ts")
	if code != 0 || stderr != "" || strings.Contains(observed, "\"syntax_errors\"") ||
		strings.Contains(observed, "\"syntax_error_count\"") {
		t.Fatalf("withheld syntax reached extract: exit %d: %s %s", code, observed, stderr)
	}
	rows, stderr, code := runCmd(t, "extract", "-rows", "-root", root, "Dockerfile", "bad.ts")
	if code != 0 || stderr != "" || strings.Contains(rows, "\"syntax_error\"") ||
		strings.Contains(rows, "\"syntax_error_count\"") {
		t.Fatalf("withheld syntax reached rows: exit %d: %s %s", code, rows, stderr)
	}
}

func TestCheckMeasuredPartialFindingsStayAdvisory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Broken.java"), []byte("class Broken { void f( { }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runCmd(t, "check", "-root", root, "-strict", "Broken.java")
	var report struct{ Files []checkFile }
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 || stderr != "" || len(report.Files) != 1 {
		t.Fatalf("partial grammar exited %d: %s %s (%v)", code, out, stderr, err)
	}
	f := report.Files[0]
	if !f.Checked || f.CheckState != "partial" || f.Clean ||
		!f.Advisory || f.SyntaxErrorCount == 0 || len(f.SyntaxErrors) == 0 {
		t.Fatalf("partial grammar withheld its diagnostics or gave a strict verdict: %+v", f)
	}
}
