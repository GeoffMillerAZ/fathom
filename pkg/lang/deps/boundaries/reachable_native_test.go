package boundaries_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/boundaries"
)

type nativeReach struct {
	Files      []string `json:"files"`
	Violations []struct {
		Rule  string `json:"rule"`
		File  string `json:"file"`
		Steps int    `json:"steps"`
	} `json:"violations"`
}

// The oracle is calibration/oracles/lang-library/lp2-51b/native.js. The
// subjects are the checkouts calibration/oracles/deps-tsjs/prepare.py makes.
func TestReachableRulesAgreeWithDependencyCruiser(t *testing.T) {
	corpus, answers := os.Getenv("FATHOM_LP2_51B_CORPUS"), os.Getenv("FATHOM_LP2_51B_NATIVE")
	if corpus == "" || answers == "" {
		t.Skip("set FATHOM_LP2_51B_CORPUS and FATHOM_LP2_51B_NATIVE")
	}
	raw, err := os.ReadFile(answers)
	if err != nil {
		t.Fatal(err)
	}
	var native map[string]nativeReach
	if err := json.Unmarshal(raw, &native); err != nil || len(native) == 0 {
		t.Fatalf("native answers: %v", err)
	}
	// The proof runs the command, so its tree assembly and limits are under test.
	tool := filepath.Join(t.TempDir(), "fathom-lang")
	build := exec.Command("go", "build", "-o", tool, "github.com/geoffmilleraz/fathom/cmd/fathom-lang")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	var pairs, deep, definitePairs, clean, definiteClean int
	for name, want := range native {
		rulesPath := filepath.Join("..", "..", "..", "..", "calibration", "oracles", "lang-library", "lp2-51b", "rules", name+".json")
		src, err := os.Open(rulesPath)
		if err != nil {
			t.Fatal(err)
		}
		rules, err := boundaries.ParseRules(src)
		src.Close()
		if err != nil {
			t.Fatal(err)
		}
		results := runBoundaries(t, tool, filepath.Join(corpus, name), rulesPath)
		violated, undecided, unjudged := map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]bool{}
		for _, result := range results {
			violated[result.ID], undecided[result.ID] = map[string]bool{}, map[string]bool{}
			// A rule that matched no file judged none, so it is clean for none.
			unjudged[result.ID] = result.MatchedFiles == 0 && result.Verdict == boundaries.VerdictUnverified
			for _, chain := range result.Chains {
				violated[result.ID][chain.File] = true
			}
			for _, file := range result.Undecided {
				undecided[result.ID][file] = true
			}
		}
		natively := map[string]map[string]bool{}
		dirty := map[string]bool{}
		var found, gap, wrong int
		for _, v := range want.Violations {
			if natively[v.Rule] == nil {
				natively[v.Rule] = map[string]bool{}
			}
			natively[v.Rule][v.File], dirty[v.File] = true, true
			pairs++
			if v.Steps > 1 {
				deep++
			}
			switch {
			case violated[v.Rule][v.File]:
				definitePairs++
				found++
			case undecided[v.Rule][v.File] || unjudged[v.Rule]:
				gap++
			default:
				t.Errorf("%s %s: natively violated %s is clean or not read", name, v.Rule, v.File)
			}
		}
		for rule, files := range violated {
			for file := range files {
				if !natively[rule][file] {
					wrong++
					t.Errorf("%s %s: violation %s is not native", name, rule, file)
				}
			}
		}
		var cleanHere, definiteHere int
		for _, file := range want.Files {
			if dirty[file] || !rules.Governs(file) {
				continue
			}
			cleanHere++
			if !slices.ContainsFunc(slices.Collect(maps.Keys(violated)), func(id string) bool { return violated[id][file] || undecided[id][file] || unjudged[id] }) {
				definiteHere++
			}
		}
		clean, definiteClean = clean+cleanHere, definiteClean+definiteHere
		t.Logf("%s: native pairs %d, violated %d, undecided %d, not native %d; natively clean files %d, clean %d",
			name, len(want.Violations), found, gap, wrong, cleanHere, definiteHere)
	}
	t.Logf("total: native pairs %d (two or more steps %d), violated %d; natively clean files %d, clean %d",
		pairs, deep, definitePairs, clean, definiteClean)
	if pairs < 200 || deep < 100 || clean < 100 {
		t.Errorf("population below the bar: pairs %d, deep %d, clean files %d", pairs, deep, clean)
	}
	if 2*definitePairs < pairs || 2*definiteClean < clean {
		t.Errorf("definite share below 0.50: pairs %d/%d, files %d/%d", definitePairs, pairs, definiteClean, clean)
	}
}

func runBoundaries(t *testing.T, tool, root, rules string) []boundaries.Result {
	t.Helper()
	out, err := exec.Command(tool, "boundaries", "--root", root, "--rules", rules).Output()
	// Exit 1 reports violations.
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		t.Fatalf("boundaries: %v", err)
	}
	var doc struct {
		Rules []boundaries.Result `json:"rules"`
	}
	if err := json.Unmarshal(out, &doc); err != nil || len(doc.Rules) == 0 {
		t.Fatalf("boundaries output: %v", err)
	}
	return doc.Rules
}
