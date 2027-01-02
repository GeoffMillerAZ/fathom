//go:build ignore

// Standalone adapter built from the pinned sibling Kit module. No Fathom
// imports or vendor changes. This checks the shape, never the truth, of work.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	modelcatalog "github.com/geoffmilleraz/agentic-kit/foundations/llmclient/model-catalog"
	"io"
	"os"
	"slices"
	"strings"

	splitwork "github.com/geoffmilleraz/agentic-kit/kits/split-work"
)

// independence accepts the coordinator's canonical, duplicate-checked
// catalog. It never trusts a worker's assertion about its own reviewer.
func independence() error {
	var question struct {
		Catalog struct {
			Models map[string]modelcatalog.ModelEntry `json:"models"`
		} `json:"catalog"`
		Judge    string `json:"judge"`
		Producer string `json:"producer"`
		Same     *bool  `json:"same_session"`
		Shared   *bool  `json:"shared_history"`
	}
	in := json.NewDecoder(os.Stdin)
	in.DisallowUnknownFields()
	if err := in.Decode(&question); err != nil {
		return err
	}
	if in.Decode(new(any)) != io.EOF || question.Same == nil || question.Shared == nil || question.Judge == "" || question.Producer == "" || question.Producer == question.Judge || len(question.Catalog.Models) == 0 {
		return errors.New("incomplete or self-assigned review")
	}
	for id, m := range question.Catalog.Models {
		if id == "" || m.ID != id || strings.TrimSpace(m.Family) == "" || m.Lineage == nil || m.Deprecated && (id == question.Judge || id == question.Producer) {
			return errors.New("unknown or retired model identity")
		}
	}
	body, err := json.Marshal(question.Catalog)
	if err != nil {
		return err
	}
	c, err := modelcatalog.Load(body)
	if err != nil {
		return err
	}
	if len(c.Validate()) != 0 {
		return errors.New("inconsistent model catalog")
	}
	violations := modelcatalog.ValidateIndependence(question.Judge, question.Producer, c,
		modelcatalog.IndependenceOpts{SameSession: *question.Same, SharedHistory: *question.Shared})
	reasons := []string{}
	for _, v := range violations {
		reasons = append(reasons, v.Kind)
	}
	slices.Sort(reasons)
	return json.NewEncoder(os.Stdout).Encode(map[string][]string{"reasons": reasons})
}

func validate(args []string) error {
	if len(args) == 1 && args[0] == "-independence" {
		return independence()
	}
	if len(args) != 1 {
		return errors.New("expected one frozen split plan")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	plan, err := splitwork.ParsePlan(raw)
	if err != nil {
		return err
	}
	advice, err := splitwork.Advise(plan)
	if err != nil {
		return err
	}
	input := json.NewDecoder(os.Stdin)
	seen := map[string]bool{}
	failed := 0
	for {
		var data json.RawMessage
		if err := input.Decode(&data); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		report, err := splitwork.ParseReport(data)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(plan.Parts, func(p splitwork.Part) bool { return p.ID == report.Part })
		if i < 0 || report.Split != plan.ID || seen[report.Part] {
			return errors.New("foreign or duplicate report")
		}
		part := plan.Parts[i]
		if report.Attempt > part.Tries {
			return errors.New("exhausted attempt budget")
		}
		if report.End == splitwork.Failed {
			if report.By != "error" || len(report.Answers) != 0 || report.Error == "" {
				return errors.New("unexpected failure type or mixed evidence")
			}
			failed++
			seen[report.Part] = true
			continue
		}
		if report.End != splitwork.Found || len(report.Answers) != len(part.Items) {
			return errors.New("expected complete report within attempt budget")
		}
		items := map[string]bool{}
		for _, ans := range report.Answers {
			if !slices.Contains(part.Items, ans.Item) || items[ans.Item] || !slices.Contains(part.Says, ans.Say) {
				return errors.New("answer outside the plan")
			}
			items[ans.Item] = true
		}
		seen[report.Part] = true
	}
	if len(seen) > 0 && len(seen) != len(plan.Parts) {
		return errors.New("incomplete report set")
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Advice  splitwork.Advice `json:"advice"`
		Reports int              `json:"reports"`
		Failed  int              `json:"failed"`
	}{advice, len(seen), failed})
}
func main() {
	if err := validate(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
