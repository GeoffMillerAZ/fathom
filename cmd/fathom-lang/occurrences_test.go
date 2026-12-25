package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestLX55OccurrencesCapabilityEvidence(t *testing.T) {
	out, stderr, code := runCmd(t, "capabilities")
	if code != 0 || stderr != "" {
		t.Fatalf("capabilities exit %d: %s", code, stderr)
	}
	var report lang.CapabilityMatrix
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	viewIndex := slices.IndexFunc(report.Views, func(v lang.CapabilityView) bool { return v.Name == "occurrences" })
	if viewIndex < 0 {
		t.Fatal("missing occurrence view")
	}
	view := report.Views[viewIndex]
	if view.Delivery != "shipped" || len(view.AnyOf) != 0 || !slices.Equal(view.Needs, []string{"read"}) {
		t.Errorf("occurrence prerequisites or delivery: %+v", view)
	}
	const reading = "docs/bench/readings/library-excellence/lx-55a-go-occurrences.md"
	named := map[string]bool{
		"go": false, "python": false, "javascript": false, "typescript": false,
		"ada": false, "alertmanager": false, "argo": false,
	}
	for _, dialect := range report.Dialects {
		if _, ok := named[dialect.ID]; ok {
			named[dialect.ID] = true
		}
		index := slices.IndexFunc(dialect.Views, func(v lang.ViewCapability) bool { return v.Name == "occurrences" })
		if index < 0 {
			t.Errorf("%s has no occurrence view", dialect.ID)
			continue
		}
		row := dialect.Views[index]
		if row.Runnable != dialect.Readable || row.Evidence == nil || row.Evidence.Reason == "" {
			t.Errorf("%s occurrence disclosure: %+v, evidence %+v", dialect.ID, row, row.Evidence)
			continue
		}
		evidence := row.Evidence
		switch dialect.ID {
		case "go":
			if row.State != "proven" || evidence.Reading != reading || evidence.Cap != "" || evidence.Row != "" {
				t.Errorf("%s Go proof: %+v, evidence %+v", dialect.ID, row, evidence)
			}
		case "python":
			const pythonReading = "docs/bench/readings/library-platform/lp2-47b-python-occurrences.md"
			if row.State != "proven" || evidence.Reading != pythonReading || evidence.Cap != "" || evidence.Row != "" {
				t.Errorf("%s Python proof: %+v, evidence %+v", dialect.ID, row, evidence)
			}
		case "javascript", "typescript":
			// JavaScript was read exactly on every native-accepted file. TypeScript skips some of them.
			const scriptReading = "docs/bench/readings/library-platform/lp2-47c-script-occurrences.md"
			state, limit := "proven", ""
			if dialect.ID == "typescript" {
				state, limit = "partial", "partial"
			}
			if row.State != state || evidence.Reading != scriptReading || evidence.Cap != limit || evidence.Row != "" {
				t.Errorf("%s script reading: %+v, evidence %+v", dialect.ID, row, evidence)
			}
		case "ada", "alertmanager", "argo":
			if row.State != "unmeasured" || evidence.Reading != "" || evidence.Cap != "unmeasured" || evidence.Row != "LX-55" {
				t.Errorf("%s fallback evidence: %+v, evidence %+v", dialect.ID, row, evidence)
			}
		case "markdown":
			const markdownReading = "docs/bench/readings/library-excellence/lx-74c-markdown-holdout.md"
			if row.State != "unmeasured" || evidence.Reading != markdownReading || evidence.Cap != "unmeasured" || evidence.Row != "" {
				t.Errorf("%s occurrence evidence: %+v, evidence %+v", dialect.ID, row, evidence)
			}
		default:
			hasSpecific := evidence.Reading == reading && evidence.Row == ""
			hasFallback := evidence.Reading == "" && evidence.Row == "LX-55"
			if row.State == "proven" {
				// internal/langcapgen and pkg/lang pin which dialects are proven. Here the reading has to be a committed file.
				_, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(evidence.Reading)))
				if err != nil || !strings.HasPrefix(evidence.Reading, "docs/bench/readings/") || evidence.Cap != "" || evidence.Row != "" {
					t.Errorf("%s proven without a committed reading: %+v, evidence %+v, %v", dialect.ID, row, evidence, err)
				}
				continue
			}
			if row.State != "unmeasured" || evidence.Cap != "unmeasured" || !(hasSpecific || hasFallback) {
				t.Errorf("%s occurrence evidence: %+v, evidence %+v", dialect.ID, row, evidence)
			}
		}
	}
	for id, present := range named {
		if !present {
			t.Errorf("missing occurrence view evidence for %s", id)
		}
	}
}

func TestLX55OccurrencesUsesExplicitLexicalOutput(t *testing.T) {
	root := t.TempDir()
	const literalPath = "feature[one]/sample#(copy).go"
	write(t, root, literalPath, "package a\n//line generated.go:700\nvar copy = \"sample\" // sample\nfunc sample() {}\n")
	write(t, root, "broken.go", "package a\nvar bad = \"unterminated\n")
	write(t, root, "second.rb", "sample = 1\n")
	out, stderr, code := runCmd(t, "occurrences", "-root", root, "sample")
	if code != 1 || stderr == "" {
		t.Fatalf("partial lexical read exit %d: %s", code, stderr)
	}
	if err := validateRows(validator(t, "occurrences"), out); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(strings.TrimSpace(out), "\n")
	if len(parts) != 2 {
		t.Fatalf("expected one file row and a summary, got %q", out)
	}
	var first occurrenceFileRow
	if err := json.Unmarshal([]byte(parts[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first.Path != literalPath || first.Dialect != "go" || first.CommentMatches != 1 ||
		first.StringMatches != 1 || len(first.Ranges) != 1 ||
		first.Ranges[0].Line != 4 || first.Ranges[0].Col != 6 {
		t.Fatalf("wrong lexical row: %+v", first)
	}
	var summary occurrenceSummaryRow
	if err := json.Unmarshal([]byte(parts[1]), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.FilesRead != 1 || summary.FilesSkipped != 2 || len(summary.Skipped) != 2 ||
		summary.Skipped[0].Path != "broken.go" || summary.Skipped[0].Reason != "unreadable" ||
		summary.Skipped[1].Path != "second.rb" || summary.Skipped[1].Reason != "unmeasured-dialect" {
		t.Fatalf("wrong scope disclosure: %+v", summary)
	}
	if _, _, code := runCmd(t, "occurrences"); code != 2 {
		t.Fatalf("expected usage status, got %d", code)
	}
}

func TestLX55OccurrencesReportsUnmeasuredFilesWithoutFailingTheGoRead(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\nvar name = 1\n")
	write(t, root, "other.rb", "name = 1\n")
	out, stderr, code := runCmd(t, "occurrences", "-root", root, "name")
	if code != 0 || stderr != "" || !strings.Contains(out, `"reason":"unmeasured-dialect"`) {
		t.Fatalf("mixed lexical read exit %d, output %q, error %q", code, out, stderr)
	}
}

func TestLX55OccurrencesRetainRangesAcrossInvalidUTF8(t *testing.T) {
	root := t.TempDir()
	sources := map[string]string{
		"line.go":  "package p\n// invalid byte: \xff\nvar needle = 1\n",
		"block.go": "package p\nvar /*\xff*/ needle = 1\n",
	}
	for name, source := range sources {
		write(t, root, name, source)
	}
	out, stderr, code := runCmd(t, "occurrences", "-root", root, "needle")
	if code != 0 || stderr != "" {
		t.Fatalf("invalid-byte occurrences exit %d: %s\n%s", code, stderr, out)
	}
	if err := validateRows(validator(t, "occurrences"), out); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if len(rows) != 3 {
		t.Fatalf("want two file rows and summary: %s", out)
	}
	want := []struct {
		path string
		span lang.SourceRange
	}{
		{"block.go", lang.SourceRange{StartByte: 20, EndByte: 26, Line: 2, Col: 11, EndLine: 2, EndCol: 17}},
		{"line.go", lang.SourceRange{StartByte: 33, EndByte: 39, Line: 3, Col: 5, EndLine: 3, EndCol: 11}},
	}
	for i, expected := range want {
		var row occurrenceFileRow
		if err := json.Unmarshal([]byte(rows[i]), &row); err != nil {
			t.Fatal(err)
		}
		if row.Path != expected.path || len(row.Ranges) != 1 || row.Ranges[0] != expected.span {
			t.Fatalf("file row %d: %+v, want %s %+v", i, row, expected.path, expected.span)
		}
		span := row.Ranges[0]
		if sources[row.Path][span.StartByte:span.EndByte] != "needle" {
			t.Fatalf("range did not read back as written: %+v", span)
		}
	}
	var summary occurrenceSummaryRow
	if err := json.Unmarshal([]byte(rows[2]), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.FilesRead != 2 || summary.FilesSkipped != 0 || len(summary.Skipped) != 0 {
		t.Fatalf("invalid-byte summary: %+v", summary)
	}
}

func TestPythonOccurrencesRowsAndSkips(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.py", "name = f'name {name}'  # name\n")
	write(t, root, "b.py", "name = (\n")
	out, stderr, code := runCmd(t, "occurrences", "-root", root, "name")
	if code != 1 || stderr == "" {
		t.Fatalf("partial Python read exit %d: %s", code, stderr)
	}
	if err := validateRows(validator(t, "occurrences"), out); err != nil {
		t.Fatal(err)
	}
	var first occurrenceFileRow
	line, rest, _ := strings.Cut(out, "\n")
	if err := json.Unmarshal([]byte(line), &first); err != nil {
		t.Fatal(err)
	}
	if first.Dialect != "python" || len(first.Ranges) != 2 || first.CommentMatches != 1 || first.StringMatches != 1 ||
		!strings.Contains(rest, `"path":"b.py","reason":"syntax-error"`) {
		t.Fatalf("wrong Python rows: %q", out)
	}
}

func TestOccurrencesListsATerraformFileThatMayReadTheName(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.tf", "output \"all\" {\n  value = module.net\n}\n")
	out, stderr, code := runCmd(t, "occurrences", "-root", root, "module.net.vpc_id")
	if code != 0 || stderr != "" || !strings.Contains(out, `"dialect":"terraform"`) || !strings.Contains(out, `"reason":"whole-value"`) {
		t.Fatalf("exit %d, output %q, error %q", code, out, stderr)
	}
	if err := validateRows(validator(t, "occurrences"), out); err != nil {
		t.Fatal(err)
	}
}

func TestOccurrencesReadsCUEAndSkipsWhatDoesNotParse(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.cue", "package a\n\n#Name: string\nx: #Name\n")
	write(t, root, "broken.cue", "a: {\n")
	out, stderr, code := runCmd(t, "occurrences", "-root", root, "#Name")
	if code != 1 || stderr == "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validateRows(validator(t, "occurrences"), out); err != nil {
		t.Fatal(err)
	}
	var row occurrenceFileRow
	if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &row); err != nil {
		t.Fatal(err)
	}
	if row.Path != "a.cue" || row.Dialect != "cue" || len(row.Ranges) != 2 || !strings.Contains(out, `"broken.cue","reason":"unreadable"`) {
		t.Fatalf("wrong rows: %s", out)
	}
}

func TestOccurrencesOfOneGoDeclaration(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":  "module example.test/m\n",
		"p/a.go":  "package p\n\nfunc F() {}\n\ntype T struct{}\n\nfunc (T) F() {}\n",
		"q/b.go":  "package q\n\nimport \"example.test/m/p\"\n\nfunc f(t p.T) { p.F(); t.F() }\n",
		"q/c.go":  "package q\n\nimport . \"example.test/m/p\"\n\nvar _ = F\n",
		"r/d.go":  "package r\n\nfunc F() { F() }\n",
		"note.md": "F\n",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "occurrences", "-root", root, "-of", "p/a.go#p.F")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], `"p/a.go"`) || !strings.Contains(lines[1], `"q/b.go"`) ||
		!strings.Contains(lines[2], `"reason":"dot-import"`) {
		t.Fatalf("rows: %s", out)
	}
	for _, line := range lines {
		if err := validator(t, "occurrences")([]byte(line + "\n")); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
	if again, _, _ := runCmd(t, "occurrences", "-root", root, "-of", "p/a.go#F"); again != out {
		t.Errorf("rerun differs: %s", again)
	}
	for code, args := range map[int][]string{1: {"-of", "p/a.go#T.F"}, 2: {"-of", "p/a.go#F", "F"}} {
		if out, stderr, got := runCmd(t, append([]string{"occurrences", "-root", root}, args...)...); got != code || out != "" {
			t.Errorf("%v: exit %d: %s%s", args, got, out, stderr)
		}
	}
}
