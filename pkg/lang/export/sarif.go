// Package export is provisional: it writes findings in interchange formats that other tools read. It imports the
// standard library only.
//
// The output is deterministic. Rules are sorted by id and results keep the caller's order.
package export

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

// sarifSchema is the published SARIF 2.1.0 schema location. It names the document and is never fetched.
const sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"

// ExcerptFingerprintKey is the partialFingerprints key a Result's Fingerprint is written under.
const ExcerptFingerprintKey = "fathomExcerpt/v1"

// KindOpen is the SARIF result kind of a question the run could not decide, such as unknown coverage.
const KindOpen = "open"

// Result is one finding.
type Result struct {
	RuleID string
	// Level is "error", "warning" or "note". Empty writes "error", or "none" when Kind is set.
	Level string
	// Kind is the SARIF result kind. Empty writes none, which SARIF reads as "fail".
	Kind    string
	Message string
	File    string // repo-relative artifact path
	Line    int    // 1-based, and 0 omits the region
	// EndLine is the region's last line. A value not past Line writes no endLine.
	EndLine int
	// Fingerprint is written under ExcerptFingerprintKey. Empty writes none.
	Fingerprint string
	// Help is the rule's help text. The first non-empty Help among a rule's results is the rule's. Empty falls
	// back to a line naming the tool and the rule.
	Help string
	// NoLocation writes no location, for a result about no one file.
	NoLocation bool
}

// Run is one SARIF run. Every empty field but Tool and Results is left out.
type Run struct {
	Tool         string
	Version      string
	AutomationID string
	// RepositoryURI and Revision write versionControlProvenance. A Revision without a URI writes nothing.
	RepositoryURI string
	Revision      string
	// Properties is the run's property bag.
	Properties map[string]any
	Results    []Result
}

// WriteSARIF writes run as a SARIF 2.1.0 log with one run. A run with no results has an empty results array, so
// it differs from a run that did not happen. It writes nothing when Properties cannot be encoded.
func WriteSARIF(w io.Writer, run Run) error {
	help := map[string]string{}
	var ids []string
	for _, r := range run.Results {
		if _, ok := help[r.RuleID]; !ok {
			ids = append(ids, r.RuleID)
		}
		if help[r.RuleID] == "" {
			help[r.RuleID] = r.Help
		}
	}
	slices.Sort(ids)
	rules := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		text := help[id]
		if text == "" {
			text = fmt.Sprintf("%s reports %s.", run.Tool, id)
		}
		rules = append(rules, map[string]any{
			"id":               id,
			"shortDescription": map[string]any{"text": id},
			"help":             map[string]any{"text": text},
		})
	}

	out := make([]map[string]any, 0, len(run.Results))
	for _, r := range run.Results {
		level := r.Level
		if level == "" {
			level = "error"
			if r.Kind != "" {
				level = "none"
			}
		}
		res := map[string]any{
			"ruleId":  r.RuleID,
			"level":   level,
			"message": map[string]any{"text": r.Message},
		}
		if r.Kind != "" {
			res["kind"] = r.Kind
		}
		if !r.NoLocation {
			loc := map[string]any{
				"artifactLocation": map[string]any{"uri": r.File},
			}
			if r.Line > 0 {
				region := map[string]any{"startLine": r.Line}
				if r.EndLine > r.Line {
					region["endLine"] = r.EndLine
				}
				loc["region"] = region
			}
			res["locations"] = []map[string]any{{"physicalLocation": loc}}
		}
		if r.Fingerprint != "" {
			res["partialFingerprints"] = map[string]any{ExcerptFingerprintKey: r.Fingerprint}
		}
		out = append(out, res)
	}

	driver := map[string]any{"name": run.Tool, "rules": rules}
	if run.Version != "" {
		driver["version"] = run.Version
	}
	body := map[string]any{
		"tool":    map[string]any{"driver": driver},
		"results": out,
	}
	if run.AutomationID != "" {
		body["automationDetails"] = map[string]any{"id": run.AutomationID}
	}
	if run.Properties != nil {
		body["properties"] = run.Properties
	}
	if run.RepositoryURI != "" {
		vcs := map[string]any{"repositoryUri": run.RepositoryURI}
		if run.Revision != "" {
			vcs["revisionId"] = run.Revision
		}
		body["versionControlProvenance"] = []map[string]any{vcs}
	}
	b, err := json.MarshalIndent(map[string]any{
		"$schema": sarifSchema,
		"version": "2.1.0",
		"runs":    []map[string]any{body},
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode SARIF: %w", err)
	}
	_, err = w.Write(append(b, '\n'))
	return err
}
