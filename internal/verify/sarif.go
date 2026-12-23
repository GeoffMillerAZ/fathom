package verify

// sarif.go — SARIF 2.1.0 for gate refusals (PC-21, docs/plans/proof-credibility.md).
// `fathom verify --format sarif` renders every refusal as one result whose
// rule id is the criterion that failed (symbol_present, test_reaches,
// lexical_oracle, …) and whose location is the plan file and the row's
// line, so a code-scanning upload or an editor problem pane shows the
// refusal at the claim. Every SARIF caller (verify, obligations, rules
// replay, config audit, intent audit, `review --receipt`, review_diff's
// receipt_sarif) shares the emitter through RenderSARIFRun with its own rule
// vocabulary and the run's provenance (EVX-2, docs/plans/portable-receipts.md).
//
// The renderer is pkg/lang/export (LP2-23). This file maps the gate onto it.
//
// Deterministic: rules are sorted by id; results keep the caller's order
// (the caller passes them in report order, which is sorted by task id).

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

// SARIFResult is one finding for renderSARIF. Fingerprint is the anchor's
// excerpt sha256 (internal/receipt's AnchorAt), "" for no anchor, a withheld
// file or an uncommitted read.
type SARIFResult = export.Result

// renderSARIF builds the SARIF 2.1.0 log for tool over results through
// export.WriteSARIF. Always valid JSON, always one run even with zero results
// (an empty results array is "the gate ran and refused nothing"; a missing run
// would be indistinguishable from "did not run"). prov, when set, adds the
// run's provenance (RenderSARIFRun); results' fingerprints are written either
// way.
func renderSARIF(tool string, results []SARIFResult, prov *RunProvenance) []byte {
	run := export.Run{Tool: tool, Results: results}
	if prov != nil {
		run.Version = prov.Producer.Version
		run.AutomationID = automationID(tool, prov.Commit)
		run.Properties = map[string]any{"fathom": prov.properties()}
		run.RepositoryURI, run.Revision = prov.RepositoryURI, prov.Commit
	}
	var out bytes.Buffer
	if err := export.WriteSARIF(&out, run); err != nil {
		// Only strings, ints and bools are encoded above; an error here is a
		// programming error, surfaced as a SARIF note rather than swallowed.
		text, _ := json.Marshal(err.Error())
		return []byte(fmt.Sprintf(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":%q}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":%s}}]}]}]}`, tool, text))
	}
	return out.Bytes()
}

// RenderSARIFRun is the shared emitter every SARIF caller renders through
// (EVX-2, EVX-3): tool's results with the run's provenance — run.properties.
// fathom (commit, clean, producer, extractor epoch), automationDetails.id,
// rule help, each anchored result's partialFingerprints["fathomExcerpt/v1"],
// and versionControlProvenance only when prov names a repository URI. Two
// renders of the same input are byte-identical.
func RenderSARIFRun(tool string, prov RunProvenance, results []SARIFResult) []byte {
	return renderSARIF(tool, results, &prov)
}

// GateSARIF collects the refusals Gate would report for reports — one
// result per failing criterion of each claimed, non-skipped task, plus,
// under strict, one warning per claimed task whose status is Unknown (the
// row's label is the rule: "no-contract", "oracle-unevaluated"). planFiles
// and reports are parallel, as cmdVerify holds them.
func GateSARIF(planFiles []string, reports []Report, strict bool) []SARIFResult {
	var out []SARIFResult
	for i, rep := range reports {
		file := ""
		if i < len(planFiles) {
			file = planFiles[i]
		}
		for _, tv := range rep.Tasks {
			if !tv.Claimed || tv.Skipped {
				continue
			}
			switch {
			case tv.Status == Fail:
				for _, c := range tv.Criteria {
					// An informational criterion (runtime_pass, I8) is
					// reported, never a refusal.
					if c.Status != Fail || informational(c.Name) {
						continue
					}
					out = append(out, SARIFResult{
						RuleID: c.Name, Level: "error",
						Message: fmt.Sprintf("%s %s: %s", tv.TaskID, tv.Title, c.Detail),
						File:    file, Line: tv.Line,
						Help: fmt.Sprintf("A plan row checked [x] failed its %s criterion: fathom verify cannot prove the claim. "+
							"Run `fathom verify --plan <plan> --row <id>` for the evidence, then fix the code or uncheck the row.", c.Name),
					})
				}
			case strict && tv.Status == Unknown:
				out = append(out, SARIFResult{
					RuleID: tv.Label, Level: "warning",
					Message: fmt.Sprintf("%s %s: claimed [x] but unknown under --strict (%s)", tv.TaskID, tv.Title, gateFailDetail(tv, true)),
					File:    file, Line: tv.Line,
					Help: fmt.Sprintf("A plan row checked [x] reads unknown (%s) under --strict: fathom verify could not evaluate it. "+
						"Give the row a contract fathom can check, or uncheck it.", tv.Label),
				})
			}
		}
	}
	return out
}
