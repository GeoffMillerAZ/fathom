package view

import (
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestLX26ReusableWorkflowJoin(t *testing.T) {
	const callerPath = ".github/workflows/caller.yml"
	const calleePath = ".github/workflows/callee.yml"
	const caller = "caller.use"
	const callee = "callee.Callee"
	from := FileResult{Path: callerPath, Result: lang.Result{
		Dialect: "github-actions",
		References: []lang.Reference{
			{From: caller, Edge: "calls_workflow", To: calleePath, Raw: "./" + calleePath, Strategy: "repo-root", Line: 4},
			{From: caller, Edge: "calls_workflow", To: "example/repo/.github/workflows/remote.yml@v1", Strategy: "repo-root", Line: 5},
			{From: caller, Edge: "uses_action", To: "example/action@v1", Strategy: "repo-root", Line: 6},
		},
		Facts: []lang.Fact{
			{Entity: caller, Key: "gha.with.EXAMPLE.class", Value: "literal"},
			{Entity: caller, Key: "gha.with.extra.class", Value: "literal"},
			{Entity: caller, Key: "gha.secrets.mode", Value: "inherit"},
		},
	}}
	to := FileResult{Path: calleePath, Result: lang.Result{
		Dialect: "github-actions",
		Symbols: []lang.Symbol{{Key: callee, Kind: "GHAWorkflow"}},
		Facts: []lang.Fact{
			{Entity: callee, Key: "gha.workflow_call", Value: "declared"},
			{Entity: callee, Key: "gha.workflow_call.input.example.present", Value: "declared"},
			{Entity: callee, Key: "gha.workflow_call.input.fallback.present", Value: "declared"},
			{Entity: callee, Key: "gha.workflow_call.input.fallback.default", Value: "defaulted"},
			{Entity: callee, Key: "gha.workflow_call.input.required.present", Value: "declared"},
			{Entity: callee, Key: "gha.workflow_call.input.required.required", Value: "true"},
			{Entity: callee, Key: "gha.workflow_call.secret.example.present", Value: "declared"},
		},
	}}
	input := []FileResult{to, from}
	got := Links(input)
	if len(got) != 3 {
		t.Fatalf("got %d links, want 3", len(got))
	}
	want := []LinkCheck{
		{Subject: "input", Name: "example", Outcome: "matched"},
		{Subject: "input", Name: "extra", Outcome: "undeclared"},
		{Subject: "input", Name: "fallback", Outcome: "defaulted"},
		{Subject: "input", Name: "required", Outcome: "missing-required"},
		{Subject: "secret", Name: "example", Outcome: "unknown"},
	}
	linked := got[0]
	if linked.Status != "linked" || linked.To == nil || *linked.To != (LinkEnd{Path: calleePath, Key: callee}) ||
		!reflect.DeepEqual(linked.Checks, want) {
		t.Fatalf("contract: %+v, want %+v", linked, want)
	}
	for _, link := range got[1:] {
		if link.Status != "unknown" || link.Reason != "remote" || link.To != nil || len(link.Checks) != 0 {
			t.Fatalf("remote: %+v", link)
		}
	}
	slices.Reverse(input)
	if again := Links(input); !reflect.DeepEqual(again, got) {
		t.Fatalf("different source order: %+v", again)
	}
}

func TestLX26LocalActionLinkRequiresOneReadableMetadataFile(t *testing.T) {
	workflow := FileResult{
		Path: ".github/workflows/ci.yml",
		Result: lang.Result{Dialect: "github-actions", References: []lang.Reference{
			{From: "job", Edge: "uses_action", Raw: "./.github/actions/unit", Line: 4},
			{From: "job", Edge: "uses_action", Raw: "./.github/actions/missing", Line: 5},
			{From: "job", Edge: "uses_action", Raw: "./.github/actions/duplicate", Line: 6},
			{From: "job", Edge: "uses_action", Raw: "./.github/actions/broken", Line: 7},
		}},
	}
	metadata := func(name string) FileResult {
		return FileResult{Path: name, Result: lang.Result{
			Dialect: "github-actions",
			Symbols: []lang.Symbol{{Name: "Action", Key: "action.Action", Kind: "GHAActionDef"}},
		}}
	}
	const target = ".github/actions/unit/action.yml"
	got := Links([]FileResult{workflow, metadata(target),
		metadata(".github/actions/duplicate/action.yml"),
		metadata(".github/actions/duplicate/action.yaml"),
		{Path: ".github/actions/broken/action.yml", Err: "permission denied"},
		metadata(".github/actions/broken/action.yaml"),
	})
	if len(got) != 4 {
		t.Fatalf("links: %+v", got)
	}
	if got[0].To == nil || got[0].To.Path != target || got[0].To.Key != "action.Action" ||
		got[0].Status != "linked" || len(got[0].Checks) != 0 {
		t.Errorf("local action: %+v", got[0])
	}
	if got[1].Reason != "target-not-in-tree" || got[1].To != nil {
		t.Errorf("missing local action: %+v", got[1])
	}
	// The runner loads action.yml first and action.yaml only when it is absent.
	if got[2].To == nil || got[2].To.Path != ".github/actions/duplicate/action.yml" ||
		got[2].Status != "linked" || got[2].Reason != "" {
		t.Errorf("action.yml precedence: %+v", got[2])
	}
	if got[3].Reason != "unreadable" || got[3].To != nil {
		t.Errorf("unreadable action.yml: %+v", got[3])
	}
}
