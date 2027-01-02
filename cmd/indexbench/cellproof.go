package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/langbench"
)

func cellConfirmation(dialect, fact, primary string) string {
	return fmt.Sprintf("confirmed %s/%s against %s\n", dialect, fact, primary)
}

// measureCellLoop uses the complete stage log and unrounded subject counts.
// The human summary drops stage notes and rounds metrics. Grade equality alone cannot prove
// a particular fact. A changed sample is incomparable, not a reader miss.
func measureCellLoop(fact string, before, after langbench.Reading, stages string, requiresCtags bool) (miss, unknown string) {
	const scope = "different or incomplete measurement scope"
	if before.Dialect != after.Dialect || before.Validate() != nil || len(before.Subjects) != len(after.Subjects) {
		return "", scope
	}
	for _, line := range strings.Split(stages, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "skip ") {
			return "", "oracle missing: lang-loop skipped one"
		}
	}
	if !cellOracles(before.Oracles, after.Oracles, requiresCtags) {
		return "", "oracle missing or changed"
	}
	if !cellCounts(fact, before) || !cellCounts(fact, after) {
		return "", scope
	}
	subjects := map[string]langbench.Subject{}
	for _, s := range before.Subjects {
		if s.Name == "" || !langbench.RevisionPattern.MatchString(s.SHA) || subjects[s.Name].Name != "" {
			return "", scope
		}
		subjects[s.Name] = s
	}
	for _, s := range after.Subjects {
		old, ok := subjects[s.Name]
		if !ok || s.SHA != old.SHA || s.Files != old.Files || s.Bytes != old.Bytes {
			return "", scope
		}
		delete(subjects, s.Name)
		if fact == "span" && old.Counts["range_eligible"] != s.Counts["range_eligible"] ||
			fact == "read" && old.Counts["oracle_defs"] != s.Counts["oracle_defs"] {
			return "", scope
		}
	}
	if fact == "read" {
		if after.LevelMet == "" || after.Metrics[langbench.MSymRecall] == nil || after.Metrics[langbench.MSymPrecision] == nil {
			return "", scope
		}
		return "", ""
	}
	n, matched := after.Counts["range_eligible"], after.Counts["range_ok"]
	if before.Counts["range_ok"] != n ||
		after.MetricTiers["range_agreement"] != before.MetricTiers["range_agreement"] {
		return "", scope
	}
	if matched < n {
		return fmt.Sprintf("range agreement %d/%d", matched, n), ""
	}
	return "", ""
}

// cellCounts checks the raw denominators as well as the aggregate, so two
// inconsistent subjects cannot offset each other. Subjects without eligible
// ranges can contribute zero to a nonempty cohort.
func cellCounts(fact string, r langbench.Reading) bool {
	var keys []string
	switch fact {
	case "span":
		keys = []string{"range_eligible", "range_ok"}
	case "read":
		keys = []string{"oracle_defs", "fathom_defs", "matched"}
	default:
		return false
	}
	for _, key := range keys {
		remaining := r.Counts[key]
		if remaining <= 0 && key != "range_ok" {
			return false
		}
		for _, s := range r.Subjects {
			n := s.Counts[key]
			if n < 0 || n > remaining {
				return false
			}
			remaining -= n
			if key == "range_ok" && n > s.Counts["range_eligible"] || key == "matched" && n > min(s.Counts["oracle_defs"], s.Counts["fathom_defs"]) {
				return false
			}
		}
		if remaining != 0 {
			return false
		}
	}
	return true
}

// Check the actual tree on both sides of the oracle run. An unchanged
// commit, file count and byte total cannot detect a same-size edit.
func cleanCellSubject(dir, expected string) bool {
	if !langbench.RevisionPattern.MatchString(expected) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitHeadTimeout)
	defer cancel()
	sha, err := subjectSHA(ctx, dir, "")
	if err != nil || sha != expected {
		return false
	}
	out, err := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", dir, "status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching", "--ignore-submodules=none").Output()
	return err == nil && len(out) == 0
}

// The reading records a merged tool inventory. Without per-subject
// evidence for a narrower set, require all of its tools on each subject.
// A documented absence of a ctags parser is not an oracle or a skip.
func cellOracles(before, observed []langbench.OracleRun, requiresCtags bool) bool {
	absent := langbench.OracleRun{Tier: "B", Tool: "universal-ctags", Status: "unavailable: universal-ctags has no parser for this dialect"}
	byTool := map[string]langbench.OracleRun{}
	for _, o := range before {
		if o.Tool == "" || o.Tier == "" || byTool[o.Tool].Tool != "" || (o.Status != "" && (requiresCtags || o != absent)) {
			return false
		}
		byTool[o.Tool] = o
	}
	ran := false
	for _, o := range observed {
		if want, ok := byTool[o.Tool]; !ok || want != o {
			return false
		}
		delete(byTool, o.Tool)
		ran = ran || o.Status == ""
	}
	for _, missing := range byTool {
		if missing != absent {
			return false
		}
	}
	return ran
}
