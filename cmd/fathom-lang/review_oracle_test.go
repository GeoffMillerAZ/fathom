package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The LX-43a pool harness grades review on the registered pool
// (calibration/oracles/lang-library/lx43-review/pool.tsv). It is opt-in:
// FATHOM_LX43_REPOS names a directory of bare clones <repo>.git outside this
// repository. Each pair is materialized from git ls-tree and git cat-file as
// the LX-42 harness does. FATHOM_LX43_OUT receives the grade as JSON, and
// FATHOM_LX43_REVISIONS receives, as JSON Lines in the LX-5 replay format,
// every Go file revision review read complete on both sides, for the native
// node grader (B3).

type reviewGrade struct {
	Pairs, PairsRefused            int
	B1Paths, B1Mismatch            int
	B8Files, B8Compared, B8Unknown int
	B8Uncounted                    int
	B9Mismatch                     int
	Revisions                      int
	LimitsHit                      map[string]int
	Properties                     map[string]map[string]int
	PropertiesByLanguage           map[string]map[string]int
	UnknownReasons                 map[string]int
	ResidualReasons                map[string]int
	E4Entries                      map[string]int
	Inputs, Resources              int
	InputsUnknown                  int
	ResourcesUnknown               int
	Failures                       map[string]int
	FileClasses                    map[string]int
	Moves                          int
	Examples                       []string
}

func TestLX43ReviewPool(t *testing.T) {
	repos := os.Getenv("FATHOM_LX43_REPOS")
	if repos == "" {
		t.Skip("FATHOM_LX43_REPOS not set")
	}
	pairs := readDeltaPairs(t, filepath.Join("..", "..", "calibration", "oracles", "lang-library", "lx43-review", "pool.tsv"))
	g := reviewGrade{LimitsHit: map[string]int{}, Properties: map[string]map[string]int{},
		PropertiesByLanguage: map[string]map[string]int{}, UnknownReasons: map[string]int{},
		ResidualReasons: map[string]int{}, E4Entries: map[string]int{}, Failures: map[string]int{}, FileClasses: map[string]int{}}
	var revisions *bufio.Writer
	if name := os.Getenv("FATHOM_LX43_REVISIONS"); name != "" {
		f, err := os.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		revisions = bufio.NewWriter(f)
		defer revisions.Flush()
	}
	ctx := context.Background()
	for _, p := range pairs {
		gradeReviewPair(ctx, t, repos, p, &g, revisions)
	}
	raw, _ := json.MarshalIndent(g, "", " ")
	t.Logf("LX-43a grade: %s", raw)
	if out := os.Getenv("FATHOM_LX43_OUT"); out != "" {
		if err := os.WriteFile(out, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if g.B1Mismatch != 0 || g.B8Uncounted != 0 || g.B9Mismatch != 0 {
		t.Fatalf("LX-43a bars: B1 mismatch %d, B8 uncounted %d, B9 mismatch %d", g.B1Mismatch, g.B8Uncounted, g.B9Mismatch)
	}
}

func gradeReviewPair(ctx context.Context, t *testing.T, repos string, p deltaPair, g *reviewGrade, revisions *bufio.Writer) {
	t.Helper()
	repo := filepath.Join(repos, p.repo+".git")
	base := t.TempDir()
	oldRoot, newRoot := filepath.Join(base, "old"), filepath.Join(base, "new")
	materialize(t, repo, p.parent, oldRoot)
	materialize(t, repo, p.child, newRoot)
	defer os.RemoveAll(base)
	// The verb's tree deadline applies to each pair, as it does on the command line.
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	doc, err := review(ctx, oldRoot, newRoot, "old", "new", 0)
	if err != nil {
		t.Fatal(err)
	}
	g.Pairs++
	example := func(s string) {
		if len(g.Examples) < 40 {
			g.Examples = append(g.Examples, p.repo+" "+p.child[:12]+": "+s)
		}
	}
	for _, l := range doc.Header.LimitsHit {
		g.LimitsHit[l]++
	}
	if doc.Header.Refused.Old != "" || doc.Header.Refused.New != "" {
		g.PairsRefused++
		g.B1Mismatch++
		example("refused " + doc.Header.Refused.Old + "|" + doc.Header.Refused.New)
		return
	}

	// B1: the changed paths, skipped and mode-only paths included, equal git
	// diff --name-status --no-renames.
	ours := map[string]bool{}
	for _, list := range [][]string{doc.Files.Added, doc.Files.Removed, doc.Files.Changed} {
		for _, name := range list {
			ours[name] = true
		}
	}
	for _, m := range doc.Files.Moved {
		ours[m.From], ours[m.To] = true, true
	}
	for _, r := range doc.Files.Residuals {
		ours[r.Path] = true
	}
	theirs := map[string]bool{}
	for _, r := range gitDiff(t, repo, p, "--no-renames") {
		theirs[deltaName(r.from)] = true
	}
	g.B1Paths += len(theirs)
	for name := range theirs {
		if !ours[name] {
			g.B1Mismatch++
			example("B1 git path not in review: " + name)
		}
	}
	for name := range ours {
		if !theirs[name] {
			// A residual may name an unchanged path the delta could not read
			// (an oversize file); it is disclosed, not a claimed change.
			if slices.ContainsFunc(doc.Files.Residuals, func(r view.DeltaResidual) bool { return r.Path == name }) {
				continue
			}
			g.B1Mismatch++
			example("B1 review path not in git: " + name)
		}
	}

	// B9: each section equals its source view.
	for _, problem := range reviewSourceMismatches(ctx, doc, oldRoot, newRoot) {
		g.B9Mismatch++
		example("B9 " + problem)
	}

	// B8: every changed file is compared or counted as unknown, never both
	// and never neither.
	compared := map[string]bool{}
	unknown := map[string]bool{}
	for _, u := range doc.Symbols.Unknown {
		unknown[u.Path] = true
		g.UnknownReasons[u.Reason]++
	}
	for _, r := range doc.Symbols.Residual {
		g.ResidualReasons[r.Reason] += r.Before + r.After
	}
	for _, f := range doc.Symbols.Files {
		for _, e := range f.Entries {
			g.E4Entries[e.Kind]++
		}
	}
	language := map[string]bool{}
	for _, c := range doc.Changed {
		g.B8Files++
		goSide := func(s *view.ReviewSide) bool { return s == nil || (s.Complete && s.Dialect == "go") }
		for _, s := range []*view.ReviewSide{c.Old, c.New} {
			if s != nil && s.Dialect != "" {
				language[s.Dialect] = true
			}
		}
		isCompared := goSide(c.Old) && goSide(c.New)
		switch {
		case isCompared && !unknown[c.Path]:
			g.B8Compared++
			compared[c.Path] = true
		case !isCompared && unknown[c.Path]:
			g.B8Unknown++
		default:
			g.B8Uncounted++
			example("B8 " + c.Path + " is neither compared nor unknown, or both")
		}
		if isCompared && revisions != nil {
			rev := map[string]any{"commit": p.child, "parent": p.parent, "path": c.Path}
			for side, root := range map[string]string{"before": oldRoot, "after": newRoot} {
				if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(c.Path))); err == nil {
					rev[side] = b
				} else {
					rev[side] = nil
				}
			}
			line, _ := json.Marshal(rev)
			revisions.Write(append(line, '\n'))
			g.Revisions++
		}
	}
	g.Inputs += len(doc.Inputs)
	g.Resources += len(doc.Resources)
	g.InputsUnknown += len(doc.InputsUnknown)
	g.ResourcesUnknown += len(doc.ResourcesUnknown)
	g.Moves += len(doc.Files.Moved)
	for _, f := range doc.Header.Failures {
		g.Failures[f.Source+"|"+f.Reason]++
	}
	for _, c := range doc.Changed {
		for _, s := range []*view.ReviewSide{c.Old, c.New} {
			if s == nil || s.FileClass == nil {
				continue
			}
			class := s.FileClass.Primary
			if class == "" {
				class = "unknown"
			}
			g.FileClasses[class]++
		}
	}
	// N43e-D8: new_syntax_error reads yes exactly when E3 lists a file, otherwise unknown, never no.
	if want := map[bool]string{true: view.ReviewYes, false: view.ReviewUnknown}[len(doc.Syntax) != 0]; doc.Properties.NewSyntaxError != want {
		t.Errorf("%s %s: new_syntax_error %q with %d syntax entries, want %s", p.repo, p.child, doc.Properties.NewSyntaxError, len(doc.Syntax), want)
	}
	props := map[string]string{
		"symbol_set": doc.Properties.SymbolSet, "signature_text": doc.Properties.SignatureText,
		"dependency_edges": doc.Properties.DependencyEdges, "new_syntax_error": doc.Properties.NewSyntaxError,
		"external_inputs": doc.Properties.ExternalInputs,
	}
	langs := make([]string, 0, len(language))
	for l := range language {
		langs = append(langs, l)
	}
	slices.Sort(langs)
	for name, value := range props {
		if g.Properties[name] == nil {
			g.Properties[name] = map[string]int{}
		}
		g.Properties[name][value]++
		if value == view.ReviewYes {
			key := name + "|" + strings.Join(langs, "+")
			if g.PropertiesByLanguage[key] == nil {
				g.PropertiesByLanguage[key] = map[string]int{}
			}
			g.PropertiesByLanguage[key][value]++
		}
	}
}
