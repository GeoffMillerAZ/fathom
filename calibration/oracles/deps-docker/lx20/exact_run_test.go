package main

import (
	"slices"
	"strings"
	"testing"
)

func TestExactRunProjection(t *testing.T) {
	const src = `FROM alpine
RUN set -eu; \
    wget -O python.tar.xz "https://example.invalid/python.tar.xz"; \
    echo "$PYTHON_SHA256 *python.tar.xz" | sha256sum -c -; \
    wget -O python.tar.xz.asc "https://example.invalid/python.tar.xz.asc"; \
    gpg --batch --verify python.tar.xz.asc python.tar.xz
FROM scratch
SHELL ["powershell", "-Command"]
RUN echo test
`
	want := []exactRow{
		{Kind: "fact", Stage: "0", Key: "docker.download.0.piped_to_shell", Value: "no", Line: 3},
		{Kind: "fact", Stage: "0", Key: "docker.download.0.verification", Value: "present", Line: 3},
		{Kind: "fact", Stage: "0", Key: "docker.download.1.piped_to_shell", Value: "no", Line: 5},
		{Kind: "fact", Stage: "0", Key: "docker.download.1.verification", Value: "present", Line: 5},
		{Kind: "unknown", Stage: "1", Key: "docker.run", Value: "shell-instruction", Line: 9},
	}
	rows := func(input string) []exactRow {
		p := exactDockerfile([]byte(input))
		if !p.Parsed {
			t.Fatal("native parser rejected fixture")
		}
		return slices.DeleteFunc(p.Rows, func(r exactRow) bool {
			return !strings.HasPrefix(r.Key, "docker.download.") && r.Key != "docker.run"
		})
	}
	if got := rows(src); !slices.Equal(got, want) {
		t.Fatalf("RUN records = %+v, want %+v", got, want)
	}
	// The checksum must be in the same RUN and the download must be a
	// standalone command in the hand-checked form. Never infer a negative
	// from source outside this narrow comparison.
	for _, altered := range []string{
		strings.Replace(src, "sha256sum -c -", "cat", 1),
		strings.Replace(src, "echo \"$PYTHON_SHA256", "true\nRUN echo \"$PYTHON_SHA256", 1),
		strings.ReplaceAll(src, "\"; \\\n", "\" | sh; \\\n"),
	} {
		for _, row := range rows(altered) {
			if row.Line == 3 {
				t.Fatalf("unsupported form graded: %+v", row)
			}
		}
	}
}
