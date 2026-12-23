package extractor

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// A block or multi-line scalar is part of the service that holds it, and a comment after it is not.
func TestComposeServiceEndsAfterItsLastValueLine(t *testing.T) {
	src := strings.Join([]string{
		"services:",
		"  web:",
		"    image: a",
		"#   ports:",
		"#     - 80",
		"    command: |",
		"      one",
		"",
		"      two",
		"",
		"  # about job",
		"  job:",
		"    entrypoint: >-",
		"      x",
		"      y",
		"    # trailing note",
		"  tail:",
		"    command: \"a",
		"      b\"",
		"volumes: {}",
		"",
	}, "\n")
	res, err := (&ComposeDocExtractor{DocExtractor: loadDockerComposeExtractor(t)}).ExtractDoorDoc("svc", "compose.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range res.Nodes {
		got = append(got, fmt.Sprintf("%s %d-%d", n.Name, n.Line, n.EndLine))
	}
	want := []string{"compose.yaml 1-20", "job 12-15", "tail 17-19", "web 2-9"}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("spans = %q, want %q", got, want)
	}
}
