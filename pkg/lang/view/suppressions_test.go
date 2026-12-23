package view_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type suppressionCase struct {
	path, dialect, src string
	want               []string
}

// Each want entry is line:tool:rule:reason:expiry, with "?" for an unreadable rule list.
var suppressionCases = []suppressionCase{
	{"a.go", "go", "package a\n\nvar s = \"//nolint\" // nolint:errcheck,gosec // why\n\nvar t = `\n//nolint\n` //nolint\n// Use //nolint with care.\n",
		[]string{"3:nolint:errcheck:true:", "3:nolint:gosec:true:", "7:nolint::false:"}},
	{"a.py", "python", "s = \"# noqa\"\nd = \"\"\"\n# type: ignore\n\"\"\"\nx = 1  # type: ignore[attr-defined]  # noqa: E501, W1\ny = 2  # NOQA\nz = 3  # noqa: ???\n# flake8: noqa\n# ruff: noqa: F401\n",
		[]string{"5:noqa:E501:false:", "5:noqa:W1:false:", "5:type-ignore:attr-defined:false:", "6:noqa::false:", "7:noqa:?:false:", "8:noqa::false:", "9:noqa:F401:false:"}},
	{"a.ts", "typescript", "const s = '// @ts-ignore';\nconst t = `eslint-disable`;\n/* eslint-disable no-console, @typescript-eslint/no-explicit-any -- why */\n// @ts-ignore\n// @ts-expect-error: why\nf(); // eslint-disable-line\n/* eslint-enable */\n",
		[]string{"3:eslint-disable:@typescript-eslint/no-explicit-any:true:", "3:eslint-disable:no-console:true:", "4:ts-ignore::false:", "5:ts-expect-error::true:", "6:eslint-disable::false:"}},
	{"a.tf", "terraform", "a = \"#tfsec:ignore:x\"\nb = <<EOT\n# checkov:skip=CKV_1:x\nEOT\n# checkov:skip=CKV_AWS_1:why\n#tfsec:ignore:aws-s3-x:exp:2030-01-02 #trivy:ignore:AVD-1\n/*\n trivy:ignore:AVD-2\n*/\n",
		[]string{"5:checkov-skip:CKV_AWS_1:true:", "6:tfsec-ignore:aws-s3-x:false:2030-01-02", "6:trivy-ignore:AVD-1:false:", "8:trivy-ignore:AVD-2:false:"}},
}

func suppressionRows(t *testing.T, got view.Suppressions) []string {
	t.Helper()
	out := []string{}
	for _, s := range got.Items {
		rule, reason := s.Rule, "false"
		if s.RuleUnknown != "" {
			rule = "?"
		}
		if s.ReasonPresent {
			reason = "true"
		}
		out = append(out, strings.Join([]string{strconv.Itoa(s.Line), s.Tool, rule, reason, s.Expiry}, ":"))
	}
	slices.Sort(out)
	return out
}

func TestReadSuppressions(t *testing.T) {
	for _, c := range suppressionCases {
		got := view.ReadSuppressions(context.Background(), c.path, []byte(c.src), lang.Result{Dialect: c.dialect})
		if rows := suppressionRows(t, got); got.Reason != "" || !slices.Equal(rows, c.want) {
			t.Errorf("%s: reason %q rows %v want %v", c.path, got.Reason, rows, c.want)
		}
	}
	for _, c := range []suppressionCase{
		{path: "b.go", dialect: "go", src: "package b\nfunc ( { //nolint\n"},
		{path: "b.tf", dialect: "terraform", src: "a = { # tfsec:ignore:x\n"},
	} {
		got := view.ReadSuppressions(context.Background(), c.path, []byte(c.src), lang.Result{Dialect: c.dialect})
		if got.Reason == "" || len(got.Items) != 0 {
			t.Errorf("%s: a file that does not parse read %+v", c.path, got)
		}
	}
	skipped := view.ReadSuppressions(context.Background(), "c.go", nil, lang.Result{Dialect: "go", Skipped: lang.SkipOversize})
	if skipped.Reason == "" {
		t.Error("a skipped file read as empty")
	}
}

// Grep truth is every literal marker the fixtures write. The strings and prose are listed by hand as not markers.
var (
	grepMarker = regexp.MustCompile(`(?i)nolint|type: ignore|(?:(?:flake8|ruff): )?noqa|eslint-disable|@ts-ignore|@ts-expect-error|checkov:skip|tfsec:ignore|trivy:ignore`)
	notMarker  = map[string][]int{"a.go": {0, 2, 4}, "a.py": {0, 1}, "a.ts": {0, 1}, "a.tf": {0, 1}}
)

// The sample is the hand-written cases above. TestReadSuppressionsCorpusRecall reads real code.
func TestReadSuppressionsRecallAgainstGrep(t *testing.T) {
	ctx := context.Background()
	for _, c := range suppressionCases {
		got := view.ReadSuppressions(ctx, c.path, []byte(c.src), lang.Result{Dialect: c.dialect})
		matched := 0
		for i, m := range grepMarker.FindAllStringIndex(c.src, -1) {
			found := slices.ContainsFunc(got.Items, func(s view.Suppression) bool {
				return s.StartByte <= m[0] && m[0]-s.StartByte <= len("// ")
			}) || slices.ContainsFunc(got.Items, func(s view.Suppression) bool {
				return s.StartByte >= m[0] && s.StartByte < m[1]
			})
			want := !slices.Contains(notMarker[c.path], i)
			if found != want {
				t.Errorf("%s: grep match %d at byte %d: reported %v", c.path, i, m[0], found)
			}
			if want {
				matched++
			}
		}
		if matched == 0 {
			t.Errorf("%s: no marker to recall", c.path)
		}
	}
}

// corpusMarker is a directive as grep finds it, from the comment sign to the end of its word.
var corpusMarker = regexp.MustCompile(`//[ \t]*(?:nolint\b|eslint-disable|@ts-ignore|@ts-expect-error)|/\*[ \t]*eslint-disable|` +
	`#[ \t]*(?:(?:flake8|ruff):[ \t]*)?noqa\b|#[ \t]*type:[ \t]*ignore\b|checkov:skip=|tfsec:ignore:|trivy:ignore:`)

// Opt-in: FATHOM_SUPPRESSIONS_CORPUS names a folder of checkouts. Grep truth is every corpusMarker match that
// is in a comment, and for Go and TypeScript opens it. The reading of 2026-12-23 had recall 1.000 and no marker
// outside a comment on prometheus/client_golang@07a649b5, pallets/flask@49943b5a, vitejs/vite@46e06b19 and
// aws-ia/terraform-aws-control_tower_account_factory@68dd8b18.
func TestReadSuppressionsCorpusRecall(t *testing.T) {
	root := os.Getenv("FATHOM_SUPPRESSIONS_CORPUS")
	if root == "" {
		t.Skip("set FATHOM_SUPPRESSIONS_CORPUS")
	}
	ctx := context.Background()
	want, found := map[string]int{}, map[string]int{}
	unread, reported := 0, 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		dialect := view.SuppressionDialect(path)
		if dialect == "" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		got := view.ReadSuppressions(ctx, path, src, lang.Result{Dialect: dialect})
		if got.Reason != "" {
			unread++
			return nil
		}
		var comments [][2]int
		if dialect == "terraform" {
			tokens, _ := hclsyntax.LexConfig(src, path, hcl.InitialPos)
			for _, k := range tokens {
				if k.Type == hclsyntax.TokenComment {
					comments = append(comments, [2]int{k.Range.Start.Byte, k.Range.End.Byte})
				}
			}
		} else {
			read := dialect
			if read == "javascript" {
				read = "typescript"
			}
			for _, s := range view.ReadLexicalSpans(ctx, path, src, lang.Result{Dialect: read}).Spans {
				if s.Class == view.LexicalComment {
					comments = append(comments, [2]int{s.Start, s.End})
				}
			}
		}
		in := func(at int) int {
			return slices.IndexFunc(comments, func(c [2]int) bool { return c[0] <= at && at < c[1] })
		}
		for _, s := range got.Items {
			reported++
			if in(s.StartByte) < 0 {
				t.Errorf("%s: byte %d reported outside a comment", path, s.StartByte)
			}
		}
		for _, m := range corpusMarker.FindAllIndex(src, -1) {
			i := in(m[0])
			if i < 0 || (dialect != "python" && dialect != "terraform" && comments[i][0] != m[0]) {
				continue
			}
			want[dialect]++
			if slices.ContainsFunc(got.Items, func(s view.Suppression) bool { return s.StartByte >= m[0] && s.StartByte < m[1] }) {
				found[dialect]++
			} else {
				t.Errorf("%s: marker at byte %d not reported", path, m[0])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, dialect := range []string{"go", "python", "typescript", "terraform"} {
		if want[dialect] == 0 {
			t.Errorf("%s: no marker to recall", dialect)
		}
	}
	t.Logf("grep truth %v, found %v, items %d, unread files %d", want, found, reported, unread)
}
