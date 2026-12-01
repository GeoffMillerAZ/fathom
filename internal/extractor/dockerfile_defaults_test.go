package extractor

import "testing"

func TestDockerfileDefaultExpansionBudget(t *testing.T) {
	d := dockerFacts{defaultBytesRemaining: 5}
	args := map[string]string{"A": "xy"}
	value, class, reason := d.wordValue("$A-$A", '\\', args, nil)
	if value != "xy-xy" || class != "defaulted" || reason != "" || d.defaultBytesRemaining != 0 {
		t.Fatalf("exact fit = %q, %s, %s, %d remaining", value, class, reason, d.defaultBytesRemaining)
	}
	value, class, reason = d.wordValue("$A", '\\', args, nil)
	if value != "" || class != "expression" || reason != "expansion-limit" {
		t.Fatalf("exhausted budget = %q, %s, %s", value, class, reason)
	}
	d.defaultBytesRemaining = 4
	value, class, reason = d.wordValue("$A-$A", '\\', args, nil)
	if value != "" || class != "expression" || reason != "expansion-limit" || d.defaultBytesRemaining != 4 {
		t.Fatalf("refused expansion = %q, %s, %s, %d remaining", value, class, reason, d.defaultBytesRemaining)
	}
	doc := DocResult{}
	d = dockerFacts{
		out: &doc, aliases: map[string]int{}, globals: args, stageNodes: map[int]int{},
		defaultBytesRemaining: 1,
	}
	d.from(DockerInstruction{Name: "FROM", Args: "$A", Line: 1, Escape: '\\'})
	if len(doc.Unresolved) != 1 || doc.Unresolved[0].Reason != "expansion-limit" {
		t.Fatalf("oversized FROM did not disclose expansion-limit: %+v", doc.Unresolved)
	}
}
