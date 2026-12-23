package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	cellRecipeDir = "docs/design/language-bringup/recipes"
	cellBriefCap  = 6 * 1024
	// cellHoldoutDir records the holdout subjects no brief may name.
	cellHoldoutDir = "docs/bench/readings/lang/holdout"
)

var (
	cellExemplar = regexp.MustCompile(`(?m)^Exemplar commit: ([0-9a-f]{7,40})$`)
	cellSentence = regexp.MustCompile(`[^.]*(?:\.\s+|\.?$)|[^.]*\.`)
)

// cmdCellBrief is `indexbench cell-brief` (docs/design/language-bringup.md §6).
func cmdCellBrief(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cell-brief", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	dialect := flags.String("dialect", "", "dialect of the cell")
	fact := flags.String("fact", "", "fact of the cell")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *dialect == "" || *fact == "" || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: indexbench cell-brief -dialect <id> -fact <name> [-root <dir>]")
		return 2
	}
	brief, err := ComposeCellBrief(*root, *dialect, *fact, execRunner)
	if err != nil {
		fmt.Fprintln(stderr, "cell-brief:", err)
		return 1
	}
	fmt.Fprint(stdout, brief)
	return 0
}

// ComposeCellBrief composes the brief of one open cell in at most cellBriefCap
// bytes: the gap from the matrix, the fact's recipe and the diff of the
// recipe's exemplar commit, cut to what is left. Nothing about a holdout is
// kept (BU-L5): not a sentence of the gap, a line of the recipe or diff, or the
// diff of a file whose path names one. It fails when the holdout list cannot be
// read. A diff that cannot be read is stated as unknown.
func ComposeCellBrief(root, dialect, fact string, run CellRunner) (string, error) {
	m, err := LoadCapabilityMatrix(filepath.Join(root, "pkg", "lang", "capabilities.json"))
	if err != nil {
		return "", errors.New("the capability matrix is not readable")
	}
	var cell *CellCapability
	for i, c := range m.Dialects[dialect] {
		if c.Name == fact {
			cell = &m.Dialects[dialect][i]
		}
	}
	if cell == nil {
		return "", fmt.Errorf("the matrix has no cell %s/%s", dialect, fact)
	}
	if cell.State != "partial" && cell.State != "unmeasured" {
		return "", fmt.Errorf("cell %s/%s is not open: %s", dialect, fact, cell.State)
	}
	recipe, err := os.ReadFile(filepath.Join(root, cellRecipeDir, fact+".md"))
	if err != nil {
		return "", fmt.Errorf("fact %s has no readable recipe", fact)
	}
	commit := cellExemplar.FindSubmatch(recipe)
	if commit == nil {
		return "", fmt.Errorf("the recipe of %s names no exemplar commit", fact)
	}

	holdout, err := holdoutNames(root)
	if err != nil {
		return "", err
	}
	var reason strings.Builder
	for _, s := range cellSentence.FindAllString(cell.Reason, -1) {
		if !holdout.MatchString(s) {
			reason.WriteString(s)
		}
	}
	gap := strings.TrimSpace(reason.String())
	if gap == "" {
		gap = "unknown: the matrix states no reason"
	}
	head := fmt.Sprintf("# cell %s/%s\n\n## Gap\n\nstate: %s\n%s\n\n## Recipe\n\n%s\n## Exemplar diff\n\n",
		dialect, fact, cell.State, firstLine(gap, 1024), dropHoldout(holdout, string(recipe)))

	out, exit, err := run(root, []string{"git", "show", "--no-color", "--no-ext-diff", "--no-textconv", "--format=", "-U2",
		string(commit[1]), "--", "cmd", "internal", "pkg", ":(exclude)**/testdata/**"})
	diff := dropHoldout(holdout, string(out))
	switch {
	case err != nil || exit != 0:
		diff = "exemplar diff unknown: git could not show the commit\n"
	case diff == "":
		diff = "exemplar diff unknown: the commit changes no code file\n"
	}
	return cutLines(head+diff, cellBriefCap), nil
}

// holdoutNames matches the word holdout, and each subject of the committed
// holdout readings by its full name or its repository name, as a whole word in
// any case. A common repository name drops more lines than it must.
func holdoutNames(root string) (*regexp.Regexp, error) {
	unread := errors.New("the holdout list is not readable")
	files, err := filepath.Glob(filepath.Join(root, cellHoldoutDir, "*.json"))
	if err != nil || len(files) == 0 {
		return nil, unread
	}
	var names []string
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, unread
		}
		var doc struct {
			Subjects []struct {
				Name string `json:"name"`
			} `json:"subjects"`
		}
		if json.Unmarshal(raw, &doc) != nil || len(doc.Subjects) == 0 {
			return nil, unread
		}
		for _, s := range doc.Subjects {
			if s.Name == "" {
				return nil, unread
			}
			names = append(names, regexp.QuoteMeta(s.Name), regexp.QuoteMeta(path.Base(s.Name)))
		}
	}
	return regexp.Compile(`(?i)holdout|(?:^|[^a-z0-9])(?:` + strings.Join(names, "|") + `)(?:$|[^a-z0-9])`)
}

// dropHoldout removes each line that names a holdout, and the whole section of
// a diff whose file path names one.
func dropHoldout(holdout *regexp.Regexp, text string) string {
	var b strings.Builder
	skip := false
	for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if strings.HasPrefix(l, "diff --git ") {
			skip = holdout.MatchString(l)
		}
		if !skip && !holdout.MatchString(l) {
			b.WriteString(l + "\n")
		}
	}
	if text == "" {
		return ""
	}
	return b.String()
}

// cutLines keeps whole lines up to limit bytes and marks a cut.
func cutLines(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	const mark = "[truncated]\n"
	s = s[:limit-len(mark)]
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[:i+1] + mark
	}
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + mark
}
