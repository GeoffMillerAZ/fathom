package view

import (
	"fmt"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// workflowRuns writes each runs link as "line status target-or-reason".
func workflowRuns(t *testing.T, name, src string, tree ...string) []string {
	t.Helper()
	dialect := lang.Result{Dialect: "github-actions"}
	files := []FileResult{{Path: name, Src: []byte(src), Result: dialect}}
	for _, p := range tree {
		files = append(files, FileResult{Path: p})
	}
	var got []string
	for _, l := range GateMissingLinks(Links(files), files) {
		if l.Edge != "runs" {
			continue
		}
		what := l.Reason
		switch {
		case l.To != nil:
			what = l.To.Path
		case l.Target != nil:
			what = l.Target.Path
		}
		got = append(got, fmt.Sprintf("%d %s %s", l.Line, l.Status, what))
	}
	return got
}

// The expected calls are the ones mvdan.cc/sh reads in the same run strings.
// The corpus comparison is in calibration/oracles/lang-library/lp2-169.
func TestWorkflowScriptLinksAgreeWithShellParser(t *testing.T) {
	const workflow = ".github/workflows/ci.yml"
	tree := []string{"x.sh", "x.py", "env.sh", "sub/x.sh", "sub/job.sh", "sub/flow.sh"}
	const head = "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"literal", head + "      - run: |\n          ./x.sh\n          bash x.sh -a\n          python x.py\n          source env.sh\n",
			[]string{"8 linked x.sh", "9 linked x.sh", "10 linked x.py", "11 linked env.sh"}},
		{"renamed", head + "      - run: ./old.sh\n", []string{"7 missing old.sh"}},
		{"no checkout", "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: ./old.sh\n",
			[]string{"6 unknown target-not-in-tree"}},
		{"reusable", "on: workflow_call\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n      - run: ./old.sh\n",
			[]string{"7 unknown target-not-in-tree"}},
		{"expression", head + "      - run: ./${{ matrix.dir }}/x.sh\n      - run: bash \"$DIR/x.sh\"\n",
			[]string{"7 unknown needs-render", "8 unknown computed-path"}},
		{"roots", head + "      - run: |\n          \"$GITHUB_WORKSPACE/x.sh\"\n          bash ${{ github.workspace }}/sub/x.sh\n          ${{ github.action_path }}/x.sh\n        working-directory: sub\n",
			[]string{"8 linked x.sh", "9 linked sub/x.sh", "10 unknown needs-render"}},
		{"step directory", head + "      - run: ./x.sh\n        working-directory: sub\n      - run: ./x.sh\n        working-directory: ${{ env.DIR }}\n",
			[]string{"7 linked sub/x.sh", "9 unknown needs-render"}},
		{"job default", "on: push\ndefaults:\n  run:\n    working-directory: nowhere\njobs:\n  a:\n    runs-on: ubuntu-latest\n    defaults:\n      run:\n        working-directory: ./sub\n    steps:\n      - run: ./job.sh\n",
			[]string{"12 linked sub/job.sh"}},
		{"workflow default", "on: push\ndefaults:\n  run:\n    working-directory: sub\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: ./flow.sh\n",
			[]string{"9 linked sub/flow.sh"}},
		{"shells", head + "      - run: ./x.sh\n        shell: pwsh\n      - run: ./x.sh\n        shell: bash -e {0}\n      - run: ./x.sh\n        shell: ${{ matrix.shell }}\n",
			[]string{"7 unknown not-read", "9 linked x.sh", "11 unknown not-read"}},
		{"windows", "on: push\njobs:\n  a:\n    runs-on: windows-latest\n    steps:\n      - run: ./x.sh\n",
			[]string{"6 unknown not-read"}},
		{"cd", head + "      - run: |\n          cd sub\n          ./x.sh\n      - run: ./x.sh\n",
			[]string{"9 unknown computed-path", "10 linked x.sh"}},
		{"checkout path", head + "      - uses: actions/checkout@v4\n        with:\n          path: other\n      - run: ./x.sh\n",
			[]string{"10 unknown working-directory-not-known"}},
		{"download", head + "      - run: curl -sSfL -o x.sh https://example.com/i\n      - run: bash x.sh\n      - run: bash old.sh\n",
			[]string{"8 unknown runtime-path", "9 unknown target-not-in-tree"}},
		{"redirect", head + "      - run: |\n          echo hi > gen.sh\n          chmod +x gen.sh\n          ./gen.sh\n",
			[]string{"10 unknown runtime-path"}},
		{"one line", head + "      - run: echo > gen.sh && ./gen.sh\n      - run: chmod +x x.sh && ./x.sh\n",
			[]string{"7 unknown runtime-path", "8 linked x.sh"}},
		{"open substitution", head + "      - run: |\n          out=\"$(./x.sh | sort\n          )\"\n",
			[]string{"8 linked x.sh"}},
		{"quoted marker", head + "      - run: |\n          echo \"v<<EOF\" >> \"$GITHUB_OUTPUT\"\n          echo $((1<<n))\n          ./x.sh\n",
			[]string{"10 linked x.sh"}},
		{"no end word", head + "      - run: |\n          cat <<EOF\n          ./x.sh\n",
			[]string{"8 unknown computed-path"}},
		{"builders", head + "      - run: cmake --build build\n      - run: ./build/gen.sh\n",
			[]string{"8 unknown target-not-in-tree"}},
		{"builder on the line", head + "      - run: go generate ./... && ./old.sh\n",
			[]string{"7 unknown target-not-in-tree"}},
		{"substitution", head + "      - run: v=$(npm run gen)\n      - run: ./old.sh\n",
			[]string{"8 unknown target-not-in-tree"}},
		{"two calls", head + "      - run: ./x.sh && ./old.sh\n",
			[]string{"7 linked x.sh", "7 unknown target-not-in-tree"}},
		{"harmless before", head + "      - run: |\n          set -eu\n          echo ok >> \"$GITHUB_ENV\"\n          if [ -d sub ]; then ls sub; fi\n          ./old.sh\n",
			[]string{"11 missing old.sh"}},
		{"artifact", head + "      - uses: actions/download-artifact@v4\n      - run: ./old.sh\n",
			[]string{"8 unknown target-not-in-tree"}},
		{"here-document", head + "      - run: |\n          cat <<'EOF' >> notes\n          ./old.sh\n          EOF\n          ./x.sh\n",
			[]string{"11 linked x.sh"}},
		{"open quote", head + "      - run: |\n          echo \"\n          ./old.sh\n          \"\n",
			[]string{"9 unknown computed-path"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := workflowRuns(t, workflow, c.src, tree...); !slices.Equal(got, c.want) {
				t.Errorf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestWorkflowScriptCompositeLinks(t *testing.T) {
	const src = "runs:\n  using: composite\n  steps:\n    - run: \"$GITHUB_ACTION_PATH/old.sh\"\n      shell: bash\n    - run: ./built-by-caller.sh\n      shell: bash\n    - run: ./tool.sh\n      shell: bash\n    - run: ${{ github.action_path }}/x.sh\n      shell: bash\n    - run: ${{ github.action_path }}/gone.sh\n      shell: bash\n"
	for name, want := range map[string][]string{
		// The steps of the caller are not read, so only the action folder
		// can lack a script.
		".github/actions/a/action.yml": {"4 missing .github/actions/a/old.sh", "6 unknown target-not-in-tree",
			"8 linked tool.sh", "10 linked .github/actions/a/x.sh", "12 unknown target-not-in-tree"},
		// A published action runs in the tree of its caller.
		"action.yml": {"4 missing old.sh", "6 unknown working-directory-not-known", "8 unknown working-directory-not-known",
			"10 linked x.sh", "12 unknown target-not-in-tree"},
	} {
		got := workflowRuns(t, name, src, ".github/actions/a/x.sh", "x.sh", "tool.sh")
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q\nwant %q", name, got, want)
		}
	}
}

func TestWorkflowScriptLinksUnread(t *testing.T) {
	if got := workflowRuns(t, ".github/workflows/ci.yml", "jobs: ["); !slices.Equal(got, []string{"0 unknown parse-error"}) {
		t.Errorf("got %q", got)
	}
}
