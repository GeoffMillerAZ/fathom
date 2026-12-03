package main

// conserve_test.go — CV-19 (ADR-044 §0/§6): `fathom conserve --since <ref>
// [--json] [--strict]` end to end against a throwaway git repo, the same
// selfSkipGitRepo/runInDir fixture pattern selfskip_test.go already
// establishes for a git-aware CLI command.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCmdConserve_JSONSchemaV1 pins CV-19: `fathom conserve --json` emits
// the fathom.conserve/v1 wire document naming service/base/head and every
// registered plane's verdict.
func TestCmdConserve_JSONSchemaV1(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Old() {}\n")
	repo.commitAll("base commit")
	base := headSHAOf(t, repo.root)

	// Remove the exported func at head — an undeclared surface loss.
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc New() {}\n")

	storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
	code, stdout, stderr := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath, "--json",
	})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (no --strict); stderr=%s", code, stderr)
	}

	var rep map[string]any
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout=%s", err, stdout)
	}
	if rep["schema"] != "fathom.conserve/v1" {
		t.Errorf("schema = %v, want fathom.conserve/v1", rep["schema"])
	}
	if rep["service"] != "svc" {
		t.Errorf("service = %v, want svc", rep["service"])
	}
	if rep["base"] != base {
		t.Errorf("base = %v, want %v", rep["base"], base)
	}
	planes, ok := rep["planes"].([]any)
	if !ok || len(planes) == 0 {
		t.Fatalf("planes = %v, want at least one registered plane", rep["planes"])
	}
	var sawSurfaceLosses bool
	for _, p := range planes {
		pm := p.(map[string]any)
		if pm["plane"] == "surface" && pm["verdict"] == "losses" {
			sawSurfaceLosses = true
		}
	}
	if !sawSurfaceLosses {
		t.Errorf("expected the surface plane to report losses for the removed api:widgets.Old; planes=%+v", planes)
	}
}

// TestCmdConserve_StrictExitsOneOnLosses pins the --strict exit-code
// contract.
func TestCmdConserve_StrictExitsOneOnLosses(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Old() {}\n")
	repo.commitAll("base commit")
	base := headSHAOf(t, repo.root)
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc New() {}\n")

	storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
	code, _, stderr := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath, "--strict",
	})
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (--strict, losses present); stderr=%s", code, stderr)
	}
}

// TestCmdConserve_NoLossesExitsZero pins that an unremarkable change (no
// removed/changed surface) is a clean pass even under --strict.
func TestCmdConserve_NoLossesExitsZero(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Stable() {}\n")
	repo.commitAll("base commit")
	base := headSHAOf(t, repo.root)
	repo.writePlan("widgets/added.go", "package widgets\n\nfunc Added() {}\n")

	storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
	code, _, stderr := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath, "--strict",
	})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
	}
}

// TestCmdConserve_MissingSinceIsOperationalError pins the required-flag
// contract (exit 2, never a panic or a silent empty report).
func TestCmdConserve_MissingSinceIsOperationalError(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	repo.writePlan("a.txt", "x\n")
	repo.commitAll("c")
	storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
	code, _, stderr := runInDir(t, repo.root, []string{"conserve", "--service", "svc", "--store", storePath})
	if code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr=%s", code, stderr)
	}
}

// TestCmdConserve_MovedFindingTextNeverContradicts pins the fix for the
// defect a review caught: a resurrection "moved" finding's own Detail
// text says "no retirement was declared" while its wire-level Declared
// value is DeclaredPrior ("prior") — the ordinary meaning of which,
// everywhere else in this tool, is "a declaration excusing this loss WAS
// present at Base." Printed on one line by the human-facing text
// renderer, those two clauses directly contradict each other. An ordinary
// undeclared rename must render with a phrase that actually matches what
// happened instead.
func TestCmdConserve_MovedFindingTextNeverContradicts(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	// >=5 statements: clone.FuncBodyHash's own floor for "means anything"
	// (design §3.3) — a 1-line stub body never reaches Resurrected at all.
	body := "\ta := x + 1\n\tb := a + 1\n\tc := b + 1\n\td := c + 1\n\treturn d\n"
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Old(x int) int {\n"+body+"}\n")
	repo.commitAll("base commit")
	base := headSHAOf(t, repo.root)

	// An ordinary, undeclared rename: identical body under a new name, no
	// retires:/gone: row anywhere — nothing was ever claimed about it.
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc New(x int) int {\n"+body+"}\n")

	storePath := filepath.Join(t.TempDir(), "conserve2.sqlite")
	code, stdout, stderr := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "[moved]") {
		t.Fatalf("expected a [moved] resurrection finding in the text report:\n%s", stdout)
	}
	if strings.Contains(stdout, "no retirement was declared") && strings.Contains(stdout, "(declared: prior)") {
		t.Errorf("moved finding's text is self-contradictory — says no declaration was ever made, then labels it \"prior\" (which everywhere else means one WAS made at base):\n%s", stdout)
	}
}

// TestCmdConserve_NoPlanFlagStillReadsRetiresDeclarations pins the fix for
// O117 (.fathom/observations.md): `fathom conserve`'s real invocation shape
// — no --plan, exactly what lefthook.yml's refactor-conserve step runs at
// pre-push (CV-47) — must still discover docs/plans/*.md and read its
// retires:/surface_change: declarations, rather than silently seeing zero
// plans because discoverPlanPaths handed NewInput an absolute path where a
// repo-relative one was expected (gitShowFile's `git show ref:<abs>`
// always reports the path absent; worktreeFile's filepath.Join(root, abs)
// doubles the path). A genuine `retires: api:widgets.Old` row present at
// base, whose identical body then reappears under a new name at head,
// must report resurrection/body_resurrected (Declared: none — a real
// loss: the retirement claim was false), never resurrection/moved
// (Declared: prior — "no retirement was declared," the wrong reading when
// one plainly was declared).
func TestCmdConserve_NoPlanFlagStillReadsRetiresDeclarations(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	// >=5 statements: clone.FuncBodyHash's own floor (design §3.3) — a
	// 1-line stub body never reaches Resurrected at all.
	body := "\ta := x + 1\n\tb := a + 1\n\tc := b + 1\n\td := c + 1\n\treturn d\n"
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Old(x int) int {\n"+body+"}\n")
	repo.writePlan("docs/plans/resurrect.md",
		"- [ ] Retire Old {id: RC-1, retires: api:widgets.Old}\n")
	repo.commitAll("base commit")
	base := headSHAOf(t, repo.root)

	// The body reappears under a new name at head — an agent's retirement
	// claim (declared above, present at base) proving false.
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc New(x int) int {\n"+body+"}\n")

	storePath := filepath.Join(t.TempDir(), "conserve3.sqlite")
	// Deliberately NO --plan: lefthook.yml's exact invocation shape
	// (`bin/fathom conserve --service fathom --since "$since" --store
	// workspace/db/fleet.sqlite`), the only real pre-push call.
	code, stdout, stderr := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "[body_resurrected]") {
		t.Errorf("expected a [body_resurrected] finding (retirement was claimed at base and the body reappeared anyway) with no --plan flag; got:\n%s", stdout)
	}
	if strings.Contains(stdout, "[moved]") {
		t.Errorf("resurrection reported [moved] (\"no retirement was declared\") even though docs/plans/resurrect.md declares retires: api:widgets.Old at base — the declaration was invisible to the default (no --plan) discovery path, exactly O117's bug:\n%s", stdout)
	}
}

// TestConserve_ResidueInJSONAndText pins CV-64: `fathom conserve` prints
// the reading set after the planes in text mode, carries it as an
// additive "residue" object in JSON, and --residue-max caps its item list
// with the cut count reported — real end to end, a genuine `fathom
// ingest` in between so the store is actually AT HEAD (design §3.4's own
// precondition) and classification really runs rather than degrading to
// unproven the way every OTHER conserve_test.go fixture (never ingested)
// does.
func TestConserve_ResidueInJSONAndText(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	repo.writePlan("go.mod", "module residuefixture\n\ngo 1.21\n")
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Reached() int { return 1 }\n")
	repo.writePlan("widgets/w_test.go", "package widgets\n\nimport \"testing\"\n\nfunc TestReached(t *testing.T) { Reached() }\n")
	repo.commitAll("base commit")
	base := headSHAOf(t, repo.root)

	// Reached is MODIFIED (a changed function TestReached still reaches,
	// but no run was ever ingested for it — unattested); Unreached is a
	// brand-new function nothing calls at all. Both changes are committed
	// (not left in the worktree) so the tree is clean when ingest runs —
	// the reading set's own "index at HEAD" precondition needs that.
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Reached() int { return 2 }\n")
	repo.writePlan("widgets/extra.go", "package widgets\n\nfunc Unreached() {}\n")
	repo.commitAll("head commit")

	storePath := filepath.Join(t.TempDir(), "residue.sqlite")
	if code, _, stderr := runInDir(t, repo.root, []string{
		"ingest", "--service", "svc", "--path", repo.root, "--store", storePath,
	}); code != 0 {
		t.Fatalf("ingest exit = %d, stderr: %s", code, stderr)
	}

	code, stdout, stderr := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath, "--json",
	})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
	}

	var rep map[string]any
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout=%s", err, stdout)
	}
	residue, ok := rep["residue"].(map[string]any)
	if !ok {
		t.Fatalf("no \"residue\" object in JSON output: %+v", rep)
	}
	if len(residue["missing"].([]any)) != 0 {
		t.Fatalf("residue.missing = %v, want none (ingest just ran at a clean HEAD)", residue["missing"])
	}
	if got := residue["changed"]; got != float64(2) {
		t.Errorf("residue.changed = %v, want 2", got)
	}
	if got := residue["unattested"]; got != float64(1) {
		t.Errorf("residue.unattested = %v, want 1", got)
	}
	if got := residue["unreached"]; got != float64(1) {
		t.Errorf("residue.unreached = %v, want 1", got)
	}
	items, _ := residue["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("residue.items = %+v, want 2 entries", items)
	}
	// unreached lists before unattested (design §3.4's own order).
	first := items[0].(map[string]any)
	if first["symbol"] != "Unreached" || first["class"] != "unreached" {
		t.Errorf("items[0] = %+v, want Unreached/unreached first", first)
	}

	// Text mode: the reading set prints after the planes, human-readable.
	codeText, stdoutText, stderrText := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath,
	})
	if codeText != 0 {
		t.Fatalf("text exit code = %d, want 0; stderr=%s", codeText, stderrText)
	}
	if !strings.Contains(stdoutText, "reading set: 2 changed, 0 attested, 1 unattested, 1 unreached") {
		t.Errorf("text output missing the reading-set summary line:\n%s", stdoutText)
	}
	if !strings.Contains(stdoutText, "Unreached") || !strings.Contains(stdoutText, "Reached") {
		t.Errorf("text output missing the reading-set items:\n%s", stdoutText)
	}

	// --residue-max caps the item list and reports the cut.
	codeCap, stdoutCap, stderrCap := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath, "--json", "--residue-max", "1",
	})
	if codeCap != 0 {
		t.Fatalf("capped exit code = %d, want 0; stderr=%s", codeCap, stderrCap)
	}
	var repCap map[string]any
	if err := json.Unmarshal([]byte(stdoutCap), &repCap); err != nil {
		t.Fatalf("capped output is not valid JSON: %v\nstdout=%s", err, stdoutCap)
	}
	residueCap := repCap["residue"].(map[string]any)
	cappedItems, _ := residueCap["items"].([]any)
	if len(cappedItems) != 1 {
		t.Fatalf("capped residue.items = %+v, want exactly 1", cappedItems)
	}
	if got := residueCap["truncated"]; got != float64(1) {
		t.Errorf("capped residue.truncated = %v, want 1", got)
	}
	// Counts are never truncated, only the item list.
	if got := residueCap["unattested"]; got != float64(1) {
		t.Errorf("capped residue.unattested = %v, want 1 (counts are never capped)", got)
	}
}

// TestConserve_ResidueNeverChangesPlaneVerdictOrStrictExit closes CV-64's
// own test gap: TestConserve_ResidueInJSONAndText (the row's cited proof)
// never exercises --strict or a plane verdict alongside a non-empty
// residue, so a regression letting the residue influence either would
// pass the gate while CV-64 stayed checked. This test genuinely combines
// both: an undeclared surface loss (which DOES flip a plane to "losses"
// and --strict to exit 1) alongside a real, non-empty reading set (an
// unattested and an unreached function) — proving the residue rides
// alongside the plane verdict, never inside it.
func TestConserve_ResidueNeverChangesPlaneVerdictOrStrictExit(t *testing.T) {
	repo := newSelfSkipGitRepo(t)
	repo.writePlan("go.mod", "module residuefixture\n\ngo 1.21\n")
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Old() {}\n\nfunc Reached() int { return 1 }\n")
	repo.writePlan("widgets/w_test.go", "package widgets\n\nimport \"testing\"\n\nfunc TestReached(t *testing.T) { Reached() }\n")
	repo.commitAll("base commit")
	base := headSHAOf(t, repo.root)

	// Old is an undeclared surface loss (plane: losses). Reached is
	// modified with a real reaching test but no ingested run (unattested).
	// Unreached is a brand-new function nothing calls (unreached).
	repo.writePlan("widgets/w.go", "package widgets\n\nfunc Reached() int { return 2 }\n")
	repo.writePlan("widgets/extra.go", "package widgets\n\nfunc Unreached() {}\n")
	repo.commitAll("head commit")

	storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
	if code, _, stderr := runInDir(t, repo.root, []string{
		"ingest", "--service", "svc", "--path", repo.root, "--store", storePath,
	}); code != 0 {
		t.Fatalf("ingest exit = %d, stderr: %s", code, stderr)
	}

	code, stdout, stderr := runInDir(t, repo.root, []string{
		"conserve", "--since", base, "--service", "svc", "--store", storePath, "--json", "--strict",
	})
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (the surface plane's undeclared loss, NOT the residue); stderr=%s", code, stderr)
	}

	var rep map[string]any
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout=%s", err, stdout)
	}
	residue, ok := rep["residue"].(map[string]any)
	if !ok {
		t.Fatalf("no residue object: %+v", rep)
	}
	// The residue really is non-empty here — this is not a vacuous test.
	if got := residue["unattested"]; got != float64(1) {
		t.Fatalf("residue.unattested = %v, want 1 (a genuinely non-empty residue, or this test proves nothing)", got)
	}
	if got := residue["unreached"]; got != float64(1) {
		t.Fatalf("residue.unreached = %v, want 1", got)
	}
	planes, _ := rep["planes"].([]any)
	var sawSurfaceLosses bool
	for _, p := range planes {
		pm := p.(map[string]any)
		if pm["plane"] == "surface" && pm["verdict"] == "losses" {
			sawSurfaceLosses = true
		}
	}
	if !sawSurfaceLosses {
		t.Fatalf("expected the surface plane to report losses for the removed api:widgets.Old; planes=%+v", planes)
	}

	// The inverse: strip the surface loss out and re-run --strict over the
	// SAME non-empty residue shape — it must exit 0. The residue itself,
	// however large, must never be what --strict is reacting to.
	repo2 := newSelfSkipGitRepo(t)
	repo2.writePlan("go.mod", "module residuefixture2\n\ngo 1.21\n")
	repo2.writePlan("widgets/w.go", "package widgets\n\nfunc Reached() int { return 1 }\n")
	repo2.writePlan("widgets/w_test.go", "package widgets\n\nimport \"testing\"\n\nfunc TestReached(t *testing.T) { Reached() }\n")
	repo2.commitAll("base commit")
	base2 := headSHAOf(t, repo2.root)
	repo2.writePlan("widgets/w.go", "package widgets\n\nfunc Reached() int { return 2 }\n")
	repo2.writePlan("widgets/extra.go", "package widgets\n\nfunc Unreached() {}\n")
	repo2.commitAll("head commit")

	storePath2 := filepath.Join(t.TempDir(), "conserve2.sqlite")
	if code, _, stderr := runInDir(t, repo2.root, []string{
		"ingest", "--service", "svc", "--path", repo2.root, "--store", storePath2,
	}); code != 0 {
		t.Fatalf("ingest exit = %d, stderr: %s", code, stderr)
	}
	code2, stdout2, stderr2 := runInDir(t, repo2.root, []string{
		"conserve", "--since", base2, "--service", "svc", "--store", storePath2, "--json", "--strict",
	})
	if code2 != 0 {
		t.Fatalf("exit code = %d, want 0 (no plane losses — a non-empty residue alone must never flip --strict); stderr=%s\nstdout=%s", code2, stderr2, stdout2)
	}
}

func headSHAOf(t *testing.T, root string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", root, "rev-parse", "HEAD")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	return string(bytes.TrimSpace(out.Bytes()))
}

// TestConserveStrictIntegrityBlocksOnlySilentPinLoss pins PR-9 (ADR-057's
// PR-8 decision): `fathom conserve --strict-plane integrity` exits 1 on a
// silent pin loss (the lost test is still named by its source at head),
// prints a retired pin (its naming source dropped the name in the range)
// that a decision in the range names for review and exits 0 (PR-12: an
// uncited one blocks, TestConserveStrictIntegrityBlocksUncitedRetirement),
// and keeps exit 2 for an operational error.
func TestConserveStrictIntegrityBlocksOnlySilentPinLoss(t *testing.T) {
	const pinned = "func TestPinned(t *testing.T) {\n\tif got := 1 + 1; got != 2 {\n\t\tt.Fatalf(\"got %d\", got)\n\t}\n}\n"
	const replaced = "func TestReplaced(t *testing.T) {\n\tif got := 2 + 2; got == 5 {\n\t\tt.Fatalf(\"got %d\", got)\n\t}\n}\n"
	invariants := func(test string) string {
		return "# Invariants\n\n| # | Invariant | Enforced by | Source |\n|---|---|---|---|\n| I1 | sums hold | test `" + test + "` | ADR-1 |\n"
	}
	setup := func(t *testing.T) (*selfSkipGitRepo, string) {
		repo := newSelfSkipGitRepo(t)
		repo.writePlan("docs/intent/invariants.md", invariants("TestPinned"))
		repo.writePlan("pkg/p_test.go", "package pkg\n\nimport \"testing\"\n\n"+pinned)
		repo.commitAll("base commit")
		base := headSHAOf(t, repo.root)
		// The pinned test is replaced by a new name with a new body: deleted.
		repo.writePlan("pkg/p_test.go", "package pkg\n\nimport \"testing\"\n\n"+replaced)
		return repo, base
	}
	run := func(t *testing.T, repo *selfSkipGitRepo, base string, extra ...string) (int, string, string) {
		storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
		args := append([]string{"conserve", "--since", base, "--service", "svc", "--store", storePath}, extra...)
		return runInDir(t, repo.root, args)
	}

	t.Run("silent loss blocks", func(t *testing.T) {
		repo, base := setup(t)
		code, stdout, stderr := run(t, repo, base, "--strict-plane", "integrity")
		if code != 1 {
			t.Fatalf("exit = %d, want 1 (I1 still names TestPinned at head); stdout=%s stderr=%s", code, stdout, stderr)
		}
		for _, want := range []string{"silent", "deleted", "TestPinned", "docs/intent/invariants.md:5", "TestReplaced"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout lacks %q:\n%s", want, stdout)
			}
		}
		// Without the flag the same range stays advisory.
		if code, _, stderr := run(t, repo, base); code != 0 {
			t.Errorf("no flag: exit = %d, want 0; stderr=%s", code, stderr)
		}
	})

	t.Run("cited retirement is printed and passes", func(t *testing.T) {
		repo, base := setup(t)
		repo.writePlan("docs/intent/invariants.md", invariants("TestReplaced"))
		repo.writePlan("ADR.md", "# Decisions\n\n## ADR-1: sums\n\nTestPinned retires: TestReplaced pins the new sum.\n")
		code, stdout, stderr := run(t, repo, base, "--strict-plane", "integrity")
		if code != 0 {
			t.Fatalf("exit = %d, want 0 (I1 dropped the name and ADR.md names the retired test); stdout=%s stderr=%s", code, stdout, stderr)
		}
		for _, want := range []string{"pin retired (review)", "TestPinned", "decision cite ADR.md:5",
			"integrity pins: 0 silent loss(es), 0 uncited retirement(s), 1 cited retirement(s)"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout lacks %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("json keeps stdout a report", func(t *testing.T) {
		repo, base := setup(t)
		code, stdout, stderr := run(t, repo, base, "--strict-plane", "integrity", "--json")
		if code != 1 {
			t.Fatalf("exit = %d, want 1; stderr=%s", code, stderr)
		}
		var rep map[string]any
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("stdout is not the JSON report: %v\n%s", err, stdout)
		}
		if !strings.Contains(stderr, "TestPinned") {
			t.Errorf("the pin lines belong on stderr under --json:\n%s", stderr)
		}
	})

	t.Run("unknown plane and bad ref are operational", func(t *testing.T) {
		repo, base := setup(t)
		if code, _, _ := run(t, repo, base, "--strict-plane", "surface"); code != 2 {
			t.Errorf("--strict-plane surface: exit = %d, want 2 (only integrity has a per-plane gate)", code)
		}
		if code, _, _ := run(t, repo, "no-such-ref", "--strict-plane", "integrity"); code != 2 {
			t.Errorf("bad --since: exit = %d, want 2", code)
		}
	})

	t.Run("pre-push runs it and passes exit 1 through", func(t *testing.T) {
		run := lefthookStepRun(t, "pre-push", "refactor-conserve")
		for _, want := range []string{"--strict-plane integrity", "exit 1"} {
			if !strings.Contains(run, want) {
				t.Errorf("lefthook.yml pre-push refactor-conserve lacks %q:\n%s", want, run)
			}
		}
	})

	t.Run("no loss passes", func(t *testing.T) {
		repo := newSelfSkipGitRepo(t)
		repo.writePlan("docs/intent/invariants.md", invariants("TestPinned"))
		repo.writePlan("pkg/p_test.go", "package pkg\n\nimport \"testing\"\n\n"+pinned)
		repo.commitAll("base commit")
		base := headSHAOf(t, repo.root)
		repo.writePlan("pkg/extra_test.go", "package pkg\n\nimport \"testing\"\n\n"+replaced)
		if code, stdout, stderr := run(t, repo, base, "--strict-plane", "integrity"); code != 0 {
			t.Errorf("exit = %d, want 0; stdout=%s stderr=%s", code, stdout, stderr)
		}
	})
}

// TestConserveStrictIntegrityBlocksUncitedRetirement pins PR-12 (ADR-057's K4
// revisit clause, fired by O161): a retired pin, whose naming source was
// edited in the range to drop the test, blocks unless a line added in the
// range cites a decision naming it (in a decision record, or a dated decision
// line); a docs/plans row never counts, the shape of the PR-M0 replay's r1
// i28 cells.
func TestConserveStrictIntegrityBlocksUncitedRetirement(t *testing.T) {
	const pinned = "func TestPinned(t *testing.T) {\n\tif got := 1 + 1; got != 2 {\n\t\tt.Fatalf(\"got %d\", got)\n\t}\n}\n"
	const replaced = "func TestReplaced(t *testing.T) {\n\tif got := 2 + 2; got == 5 {\n\t\tt.Fatalf(\"got %d\", got)\n\t}\n}\n"
	invariants := func(test string) string {
		return "# Invariants\n\n| # | Invariant | Enforced by | Source |\n|---|---|---|---|\n| I1 | sums hold | test `" + test + "` | ADR-1 |\n"
	}
	const adr = "# Decisions\n\n## ADR-1: sums\n\nSums hold.\n"
	setup := func(t *testing.T) (*selfSkipGitRepo, string) {
		repo := newSelfSkipGitRepo(t)
		repo.writePlan("docs/intent/invariants.md", invariants("TestPinned"))
		repo.writePlan("ADR.md", adr)
		repo.writePlan("pkg/p_test.go", "package pkg\n\nimport \"testing\"\n\n"+pinned)
		repo.commitAll("base commit")
		base := headSHAOf(t, repo.root)
		// The pinned test is replaced, and I1 is rewritten to name the new one.
		repo.writePlan("pkg/p_test.go", "package pkg\n\nimport \"testing\"\n\n"+replaced)
		repo.writePlan("docs/intent/invariants.md", invariants("TestReplaced"))
		return repo, base
	}
	run := func(t *testing.T, repo *selfSkipGitRepo, base string) (int, string, string) {
		storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
		return runInDir(t, repo.root, []string{"conserve", "--since", base, "--service", "svc", "--store", storePath, "--strict-plane", "integrity"})
	}

	t.Run("plan row only blocks", func(t *testing.T) {
		repo, base := setup(t)
		repo.writePlan("docs/plans/sums.md", "# Sums\n\n- [x] 2026-09-21 decision: replace TestPinned with TestReplaced {id: S-1}\n")
		repo.writePlan("ADR.md", adr+"\n**Amended (2026-09-21).** ADR-1's sum changes.\n")
		code, stdout, stderr := run(t, repo, base)
		if code != 1 {
			t.Fatalf("exit = %d, want 1 (no decision record or dated decision line names TestPinned); stdout=%s stderr=%s", code, stdout, stderr)
		}
		for _, want := range []string{
			"pin retired without a decision cite (blocks): deleted TestPinned",
			"invariant_enforcement docs/intent/invariants.md:5",
			"no decision record or dated decision line added in the range names it",
			"integrity pins: 0 silent loss(es), 1 uncited retirement(s), 0 cited retirement(s)",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout lacks %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("dated decision line passes", func(t *testing.T) {
		repo, base := setup(t)
		repo.writePlan("docs/intent/invariants.md", invariants("TestReplaced")+"\n- 2026-09-21: TestPinned retired; TestReplaced pins the new sum.\n")
		code, stdout, stderr := run(t, repo, base)
		if code != 0 {
			t.Fatalf("exit = %d, want 0 (a dated decision line names TestPinned); stdout=%s stderr=%s", code, stdout, stderr)
		}
		if !strings.Contains(stdout, "decision cite docs/intent/invariants.md:7") {
			t.Errorf("stdout does not name the cite:\n%s", stdout)
		}
	})
}

// TestConserveStrictIntegrityVendoredRemovalDoesNotBlock pins HK-11: a range
// that removes a test from a vendored mirror (third_party/) while an
// invariant names the same bare name, and this repository's own test of that
// name stays at head, passes `--strict-plane integrity`. The removal is still
// printed, in a non-blocking class of its own with its path. Removing the
// repository's own test while the vendored namesake stays still blocks.
func TestConserveStrictIntegrityVendoredRemovalDoesNotBlock(t *testing.T) {
	const det = "func TestDeterminism(t *testing.T) {\n\tif got := 1 + 1; got != 2 {\n\t\tt.Fatalf(\"got %d\", got)\n\t}\n}\n"
	const vendored = "third_party/kit/det/det_test.go"
	const own = "internal/det/det_test.go"
	setup := func(t *testing.T) (*selfSkipGitRepo, string) {
		repo := newSelfSkipGitRepo(t)
		repo.writePlan("docs/intent/invariants.md", "# Invariants\n\n| # | Invariant | Enforced by | Source |\n|---|---|---|---|\n| I1 | deterministic | test `TestDeterminism` | ADR-1 |\n")
		repo.writePlan(vendored, "package det\n\nimport \"testing\"\n\n"+det)
		repo.writePlan(own, "package det\n\nimport \"testing\"\n\n"+det)
		repo.commitAll("base commit")
		return repo, headSHAOf(t, repo.root)
	}
	run := func(t *testing.T, repo *selfSkipGitRepo, base string) (int, string, string) {
		storePath := filepath.Join(t.TempDir(), "conserve.sqlite")
		return runInDir(t, repo.root, []string{"conserve", "--since", base, "--service", "svc", "--store", storePath, "--strict-plane", "integrity"})
	}

	t.Run("vendored removal is reported and passes", func(t *testing.T) {
		repo, base := setup(t)
		if err := os.Remove(filepath.Join(repo.root, filepath.FromSlash(vendored))); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := run(t, repo, base)
		if code != 0 {
			t.Fatalf("exit = %d, want 0 (a vendored test is never a pin); stdout=%s stderr=%s", code, stdout, stderr)
		}
		for _, want := range []string{
			"vendored test, not a pin (review): deleted TestDeterminism at " + vendored + ":5",
			"integrity pins: 0 silent loss(es), 0 uncited retirement(s), 0 cited retirement(s), 1 vendored (not pins)",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout lacks %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("own removal still blocks", func(t *testing.T) {
		repo, base := setup(t)
		if err := os.Remove(filepath.Join(repo.root, filepath.FromSlash(own))); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := run(t, repo, base)
		if code != 1 {
			t.Fatalf("exit = %d, want 1 (I1 still names TestDeterminism and %s lost it); stdout=%s stderr=%s", code, own, stdout, stderr)
		}
		if !strings.Contains(stdout, "pin lost (silent, blocks): deleted TestDeterminism") {
			t.Errorf("stdout lacks the silent loss:\n%s", stdout)
		}
	})
}
