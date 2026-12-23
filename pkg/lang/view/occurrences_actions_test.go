package view

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const actionsWorkflow = `name: ci
on: push
jobs:
  build:
    runs-on: ubuntu-latest
    # secrets.TOKEN in a comment
    outputs:
      v: ${{ steps.a.outputs.v }}
    steps:
      - id: a
        run: |
          echo "secrets.TOKEN is plain shell text"
          echo "${{ secrets.Token }}" "${{ secrets['TOKEN'] }}"
        env:
          T: '${{ secrets[''TOKEN''] }}'
          U: ${{ secrets[matrix.key] }}
          V: "${{ toJSON(secrets) }}"
          W: ${{ format('secrets.TOKEN {0}', vars.X) }}
  deploy:
    needs: [build]
    if: needs.build.outputs.v == '1' && contains(needs.*.result, 'success')
    runs-on: ubuntu-latest
    steps:
      - if: secrets.TOKEN != ''
        run: echo ${{ needs.build.outputs.v }}
  call:
    needs: build
    uses: ./.github/workflows/other.yml
    secrets: inherit
`

func actionsRows(t *testing.T, path, name, src string) string {
	t.Helper()
	got := ReadOccurrences(context.Background(), fstest.MapFS{path: {Data: []byte(src)}}, name, TreeOptions{})
	var out []string
	for _, f := range got.Files {
		if f.Dialect != "github-actions" {
			t.Fatalf("dialect = %q", f.Dialect)
		}
		for _, r := range f.Ranges {
			out = append(out, fmt.Sprintf("%d:%s", r.Line, src[r.StartByte:r.EndByte]))
		}
		for _, u := range f.Unknown {
			out = append(out, fmt.Sprintf("?%d:%s", u.Range.Line, u.Reason))
		}
		out = append(out, fmt.Sprintf("c%d s%d", f.CommentMatches, f.StringMatches))
	}
	for _, s := range got.Skipped {
		out = append(out, "skip "+s.Reason)
	}
	return strings.Join(out, "; ")
}

func TestActionsOccurrencesReadExpressionContexts(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"secrets.TOKEN", "13:secrets.Token; 13:secrets['TOKEN']; 15:secrets[''TOKEN'']; 24:secrets.TOKEN; ?16:computed-access; ?17:whole-value; ?29:secrets-inherit; c1 s2"},
		{"needs.build.outputs.v", "21:needs.build.outputs.v; 25:needs.build.outputs.v; c0 s0"},
		{"needs.build.result", "21:needs.*.result; c0 s0"},
		{"needs.build", "20:build; 21:needs.build; 21:needs.*; 25:needs.build; 27:build; c0 s0"},
		{"steps.a.outputs.v", "8:steps.a.outputs.v; c0 s0"},
		{"matrix.key", "16:matrix.key; c0 s0"},
		{"vars.x", "18:vars.X; c0 s0"},
		{"secrets.TOK", "?16:computed-access; ?17:whole-value; ?29:secrets-inherit; c0 s0"},
	} {
		if got := actionsRows(t, ".github/workflows/ci.yml", tc.name, actionsWorkflow); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

func TestActionsOccurrencesReadOnlyContextNamesInActionFiles(t *testing.T) {
	const action = "runs:\n  using: composite\n  steps:\n    - if: inputs.debug == 'true'\n      run: echo ${{ inputs.debug }}\n      shell: sh\n"
	if got, want := actionsRows(t, "a/action.yml", "inputs.debug", action), "4:inputs.debug; 5:inputs.debug; c0 s0"; got != want {
		t.Errorf("action: got %s, want %s", got, want)
	}
	for _, tc := range []struct{ path, name, src, want string }{
		{"a/action.yml", "debug", action, "skip unmeasured-dialect"},
		{"deploy/values.yml", "inputs.debug", action, "skip unmeasured-dialect"},
		{".github/workflows/bad.yml", "inputs.debug", "jobs: [\n", "skip syntax-errors"},
		{".github/workflows/open.yml", "inputs.debug", "a: ${{ inputs.debug\n", "?1:unclosed-expression; c0 s0"},
	} {
		if got := actionsRows(t, tc.path, tc.name, tc.src); got != tc.want {
			t.Errorf("%s %s: got %s, want %s", tc.path, tc.name, got, tc.want)
		}
	}
}

func TestActionsOccurrencesReadOtherSpellings(t *testing.T) {
	const workflow = `on:
  workflow_call:
    outputs:
      o:
        value: ${{ jobs.b.outputs.v }}
env:
  C: &c secrets.T != ''
jobs:
  b:
    needs: &d [a]
    steps:
      - if: *c
        run: echo ${{ github.event.inputs.debug }}
      - if: >
          secrets.
          T != ''
        run: echo ${{ fromJSON(vars.J).env.x || env.x }}
  c:
    needs: *d
    steps:
      - run: echo ${{ toJSON(github.event) }}
`
	for _, tc := range []struct{ name, want string }{
		{"needs.b.outputs.v", "5:jobs.b.outputs.v; c0 s0"},
		{"needs.a", "10:a; ?19:unplaced; c0 s0"},
		{"inputs.debug", "13:github.event.inputs.debug; ?21:whole-value; c0 s0"},
		{"secrets.T", "?12:unplaced; ?15:unplaced; c0 s1"},
		{"env.x", "17:env.x; c0 s0"},
	} {
		got := actionsRows(t, ".github/workflows/w.yml", tc.name, workflow)
		if got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
	const action = "runs:\n  using: node20\n  post-if: inputs.debug == 'true'\n"
	if got, want := actionsRows(t, "action.yml", "inputs.debug", action), "3:inputs.debug; c0 s0"; got != want {
		t.Errorf("post-if: got %s, want %s", got, want)
	}
	// yaml counts U+2028 and a lone carriage return as line breaks.
	const breaks = "# c\u2028\u2028\nb: ${{ secrets.T }}\rc: ${{ secrets.T }}\n"
	got := ReadOccurrences(context.Background(), fstest.MapFS{"action.yml": {Data: []byte(breaks)}}, "secrets.T", TreeOptions{})
	if len(got.Files) != 1 || len(got.Files[0].Ranges) != 2 || got.Files[0].Ranges[0].StartByte == got.Files[0].Ranges[1].StartByte {
		t.Errorf("line breaks: %+v", got)
	}
}

// Each of these took seconds and gigabytes when a search ran past its scalar or a path was copied at every level.
func TestActionsOccurrencesStayLinear(t *testing.T) {
	for name, src := range map[string]string{
		"folded keys":      "b: >\n  ${{\n" + strings.Repeat("  secrets['a\n  b']\n", 20_000) + "  }}\n",
		"many expressions": "b: " + strings.Repeat("xxxxxxxxxxxxxxxxxxxx${{a}}", 36_000) + "\n",
		"deep nesting":     "b: " + strings.Repeat("[", 9_000) + strings.Repeat("]", 9_000) + "\n",
		"one long line":    "b: [" + strings.Repeat("x, ", 200_000) + "x]\n",
	} {
		start := time.Now()
		actionsRows(t, "action.yml", "secrets.T", src)
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}
