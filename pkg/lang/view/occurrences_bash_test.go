package view

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const bashOccurrenceFixture = `#!/usr/bin/env bash
# deploy in a comment
deploy() { :; }
function other { deploy; \deploy; time deploy; }
trap deploy EXIT
complete -F deploy tool
trap 'deploy' INT
echo "deploy text" 'deploy' deploy
cat <<END
deploy $deploy ${deploy} deploy
END
deploy=1
echo $deploy ${deploy:-x} "${#deploy}"
declare -a deploy
local deploy=2
export deploy
unset -f deploy
read -r -p deploy deploy
printf -v deploy %s x
getopts ab deploy
(( deploy += 1 ))
echo $(( deploy + 1 )) ${list[deploy]}
for deploy in a b; do :; done
[[ -v deploy ]]
[[ $x == deploy ]]
`

func TestBashOccurrences(t *testing.T) {
	files := fstest.MapFS{
		"a.sh":   {Data: []byte(bashOccurrenceFixture)},
		"b.bash": {Data: []byte("my-fn() { :; }\nmy-fn\necho 'my-fn x-my-fn'\n")},
		"tool":   {Data: []byte("deploy\n")},
	}
	got := ReadOccurrences(t.Context(), files, "deploy", TreeOptions{})
	if got.FilesRead != 2 || len(got.Files) != 2 || got.Files[0].Dialect != "bash" {
		t.Fatalf("result = %+v", got)
	}
	if !slices.Equal(got.Skipped, []TreeSkip{{Path: "tool", Reason: SkipUnmeasuredDialect}}) {
		t.Fatalf("skipped = %+v", got.Skipped)
	}
	var lines []uint64
	for _, at := range got.Files[0].Ranges {
		if text := bashOccurrenceFixture[at.StartByte:at.EndByte]; text != "deploy" {
			t.Errorf("range text %q", text)
		}
		lines = append(lines, at.Line)
	}
	want := []uint64{3, 4, 4, 4, 5, 6, 10, 10, 12, 13, 13, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 22, 23, 24}
	if !slices.Equal(lines, want) {
		t.Errorf("lines = %v, want %v", lines, want)
	}
	// Lines 7 to 11, 18 and 25 hold the literal text.
	if f := got.Files[0]; f.CommentMatches != 1 || f.StringMatches != 8 {
		t.Errorf("comments = %d, strings = %d", f.CommentMatches, f.StringMatches)
	}

	dashed := ReadOccurrences(t.Context(), files, "my-fn", TreeOptions{}).Files[1]
	if len(dashed.Ranges) != 2 || dashed.StringMatches != 1 {
		t.Errorf("dashed = %+v", dashed)
	}
}

func TestBashOccurrencesSkipsAFileItCannotRead(t *testing.T) {
	for name, source := range map[string]string{
		"error": "deploy() {\n",
		// The grammar reads the second line as words of the first.
		"glued": "echo x\n\\deploy\n",
	} {
		got := ReadOccurrences(t.Context(), fstest.MapFS{"a.sh": {Data: []byte(source)}}, "deploy", TreeOptions{})
		if len(got.Files) != 0 || !slices.Equal(got.Skipped, []TreeSkip{{Path: "a.sh", Reason: "syntax-error"}}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A newline in a string is not that defect.
	got := ReadOccurrences(t.Context(), fstest.MapFS{"a.sh": {Data: []byte("echo a \\\n  b \"c\n" + strings.Repeat("d", 3) + "\"\n")}}, "deploy", TreeOptions{})
	if len(got.Files) != 1 {
		t.Errorf("continuation: %+v", got)
	}
}

func TestBashOccurrencesInSubscriptsAndHeredocs(t *testing.T) {
	src := "echo ${a[zz+1]} \"${a[n-zz]}\"\n" +
		"a[zz+1]=x\n" +
		"x=$((a[zz+1]))\n" +
		"cat <<E\nv=$((zz+1))\n  $zz text zz\n  ${zz} \\$zz `zz`\nE\n" +
		"cat <<-E\n\t$zz\n\tE\n" +
		"cat <<'E'\n$zz\nE\n"
	got := ReadOccurrences(t.Context(), fstest.MapFS{"a.sh": {Data: []byte(src)}}, "zz", TreeOptions{})
	if got.FilesRead != 1 || len(got.Files) != 1 {
		t.Fatalf("result = %+v", got)
	}
	var lines []uint64
	for _, at := range got.Files[0].Ranges {
		if text := src[at.StartByte:at.EndByte]; text != "zz" {
			t.Errorf("range text %q", text)
		}
		lines = append(lines, at.Line)
	}
	if want := []uint64{1, 1, 2, 3, 5, 6, 7, 10}; !slices.Equal(lines, want) {
		t.Errorf("lines = %v, want %v", lines, want)
	}
	// The plain word, the escaped one and the one in backticks, and the quoted body.
	if got.Files[0].StringMatches != 4 {
		t.Errorf("string matches = %d, want 4", got.Files[0].StringMatches)
	}
}

func TestBashOccurrencesReadsAJoinedOptionValue(t *testing.T) {
	for source, want := range map[string]int{
		"printf -vdeploy %s x\n":   1,
		"read -radeploy\n":         1,
		"complete -Fdeploy tool\n": 1,
		"printf %s -vdeploy\n":     0,
		"read -pdeploy x\n":        0,
	} {
		got := ReadOccurrences(t.Context(), fstest.MapFS{"a.sh": {Data: []byte(source)}}, "deploy", TreeOptions{})
		uses := 0
		for _, f := range got.Files {
			for _, at := range f.Ranges {
				if source[at.StartByte:at.EndByte] == "deploy" {
					uses++
				}
			}
		}
		if uses != want {
			t.Errorf("%q: %d uses, want %d", source, uses, want)
		}
	}
}
