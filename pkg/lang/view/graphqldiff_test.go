package view_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func graphqlDiff(before, after string) view.GraphQLDiff {
	return view.DiffGraphQLSchema(context.Background(), []byte(before), []byte(after))
}

func graphqlRows(d view.GraphQLDiff) []string {
	rows := []string{}
	for _, c := range d.Changes {
		rows = append(rows, strings.Join([]string{c.Class, c.Kind, c.Type, c.Field, c.Argument, c.Member, c.Reason}, " "))
	}
	return rows
}

func TestDiffGraphQLSchemaLinesAndSafeChanges(t *testing.T) {
	got := graphqlDiff("type Query {\n  a: Int\n  b: Int\n}\ninput I { n: Int! }\n",
		"# moved\ntype Query {\n  a: Int!\n\n  c(x: Int = 1): Int\n}\ninput I { n: Int = 3 }\n")
	want := []view.GraphQLChange{
		{Kind: "FIELD_TYPE_CHANGED", Class: "safe", Type: "I", Field: "n", OldLine: 5, NewLine: 7},
		{Kind: "DEFAULT_VALUE_CHANGED", Class: "safe", Type: "I", Field: "n", OldLine: 5, NewLine: 7},
		{Kind: "FIELD_TYPE_CHANGED", Class: "safe", Type: "Query", Field: "a", OldLine: 2, NewLine: 3},
		{Kind: "FIELD_REMOVED", Class: "breaking", Type: "Query", Field: "b", OldLine: 3},
		{Kind: "FIELD_ADDED", Class: "safe", Type: "Query", Field: "c", NewLine: 5},
	}
	slices.SortFunc(want[:2], func(a, b view.GraphQLChange) int { return strings.Compare(a.Kind, b.Kind) })
	if got.State != view.GraphQLCompared || !reflect.DeepEqual(got.Changes, want) {
		t.Errorf("got %s %+v", got.State, got.Changes)
	}
	if same := graphqlDiff("type Query { a: Int }", "type Query { a: Int }"); same.Changes == nil || len(same.Changes) != 0 {
		t.Errorf("equal documents: %+v", same)
	}
}

func TestDiffGraphQLSchemaUnknownForUndefinedTypes(t *testing.T) {
	got := graphqlRows(graphqlDiff(
		"type Query { a: Other  b: Int }\nextend type Far { x: Int  y: Int }\nunion U = Query | Away\ntype Left { a: Int }\n",
		"type Query { a: Int  b: Int  c: Other }\nextend type Far { x: Int }\nunion U = Query\ntype Keeps { l: Left }\n"))
	want := []string{
		"unknown FIELD_REMOVED Far y   undefined_type",
		"safe TYPE_ADDED Keeps    ",
		"unknown TYPE_REMOVED Left    undefined_type",
		"unknown FIELD_CHANGED_KIND Query a   undefined_type",
		"unknown FIELD_ADDED Query c   undefined_type",
		"unknown TYPE_REMOVED_FROM_UNION U   Away undefined_type",
	}
	// Keeps names a type its document no longer defines, and so is the added type's own field.
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestDiffGraphQLSchemaUnknownForUndefinedDirectives(t *testing.T) {
	const gone = "directive @auth(role: String) on FIELD_DEFINITION\n"
	for _, c := range []struct{ before, after, want string }{
		{gone + "type Query { a: Int @auth }", "type Query { a: Int @auth }", "unknown DIRECTIVE_REMOVED @auth    undefined_directive"},
		{gone + "type Query { a: Int }", "type Query { a: Int }\nschema @auth { query: Query }", "unknown DIRECTIVE_REMOVED @auth    undefined_directive"},
		{gone + "type Query { a: Int }", "type Query { a(x: Int @auth): Int }", "unknown DIRECTIVE_REMOVED @auth    undefined_directive"},
		{gone + "type Query { a: Int @auth }", "type Query { a: Int }", "breaking DIRECTIVE_REMOVED @auth    "},
		{"type Query { a: Int @auth }", gone + "type Query { a: Int @auth }", "unknown DIRECTIVE_ADDED @auth    undefined_directive"},
	} {
		rows := graphqlRows(graphqlDiff(c.before, c.after))
		if !slices.ContainsFunc(rows, func(r string) bool { return r == c.want }) {
			t.Errorf("%q to %q: got %q, want %q", c.before, c.after, rows, c.want)
		}
	}
}

func TestDiffGraphQLSchemaRepeatedFieldAndEscapes(t *testing.T) {
	const once = `type Query { "say \"hi\"" a(x: String = "a\nb"): Int }`
	got := graphqlDiff(once, `type Query { """a \""" quote""" a(x: String = """
  a
  b
  """): Int  a(x: String = "a\nb"): Int }`)
	if got.State != view.GraphQLCompared || len(got.Changes) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestDiffGraphQLSchemaUnreadDocuments(t *testing.T) {
	const ok = "type Query { a: Int }"
	for src, reason := range map[string]string{
		"type Query { a: }":                    "syntax_error",
		"":                                     "syntax_error",
		"query Q { a }\nfragment F on T {a}":   "operations_only",
		"type A { a: Int }\ntype A { b: Int }": "duplicate_definition",
		"type A { a: Int }\nextend type A { a: ID }":   "duplicate_definition",
		"type A { a: Int }\nextend input A { b: Int }": "duplicate_definition",
		strings.Repeat("# x\n", 1<<20) + ok:            "too_large",
	} {
		for _, got := range []view.GraphQLDiff{graphqlDiff(src, ok), graphqlDiff(ok, src)} {
			if got.State != view.GraphQLUnknown || got.Changes != nil || len(got.Unread) != 1 || got.Unread[0].Reason != reason {
				t.Errorf("%.40q: got %+v, want %s", src, got, reason)
			}
		}
	}
}

type graphqlPair struct {
	Subject, Before, After string
	Native                 []string
}

// TestGraphQLChangesAgreeWithGraphQLJS holds the breaking and dangerous changes equal to graphql-js 16.14.2 by kind,
// type, field, argument and member. The hand-written pairs always run. FATHOM_LP2_67D_CORPUS names a folder made by
// calibration/oracles/lang-library/lp2-67d and adds the revisions of the pinned schemas and the bar.
func TestGraphQLChangesAgreeWithGraphQLJS(t *testing.T) {
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// compare returns false when the answer differs from the native one.
	compare := func(name string, got view.GraphQLDiff, native []string) bool {
		if got.State != view.GraphQLCompared {
			t.Errorf("%s: unread %+v", name, got.Unread)
			return false
		}
		keys := []string{}
		for _, c := range got.Changes {
			if c.Class == view.GraphQLBreaking || c.Class == view.GraphQLDangerous {
				keys = append(keys, strings.Join([]string{c.Kind, c.Type, c.Field, c.Argument, c.Member}, "|"))
			}
		}
		slices.Sort(keys)
		if slices.Equal(keys, native) {
			return true
		}
		only := func(a, b []string) (out []string) {
			for _, k := range a {
				if !slices.Contains(b, k) && len(out) < 8 {
					out = append(out, k)
				}
			}
			return out
		}
		t.Errorf("%s: only ours %q, only graphql-js %q", name, only(keys, native), only(native, keys))
		return false
	}

	dir := filepath.Join("testdata", "graphqldiff")
	var hand map[string][]string
	if err := json.Unmarshal(read(filepath.Join(dir, "native.json")), &hand); err != nil || len(hand) == 0 {
		t.Fatalf("native.json: %v", err)
	}
	for name, native := range hand {
		compare(name, view.DiffGraphQLSchema(context.Background(),
			read(filepath.Join(dir, name+".old.graphql")), read(filepath.Join(dir, name+".new.graphql"))), native)
	}

	corpus := os.Getenv("FATHOM_LP2_67D_CORPUS")
	if corpus == "" {
		return
	}
	var pairs []graphqlPair
	if err := json.Unmarshal(read(filepath.Join(corpus, "pairs.json")), &pairs); err != nil {
		t.Fatal(err)
	}
	var changed, breaking, dangerous, differ, notAlone, unreadAlone int
	kinds, bySubject := map[string]int{}, map[string]int{}
	// Each document is over a megabyte, so the pairs are read side by side.
	answers := make([]view.GraphQLDiff, len(pairs))
	var wait sync.WaitGroup
	limit := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i, p := range pairs {
		if p.Native == nil {
			continue
		}
		before, after := read(filepath.Join(corpus, p.Before)), read(filepath.Join(corpus, p.After))
		limit <- struct{}{}
		wait.Add(1)
		go func() {
			defer func() { <-limit; wait.Done() }()
			answers[i] = view.DiffGraphQLSchema(context.Background(), before, after)
		}()
	}
	wait.Wait()
	for i, p := range pairs {
		if p.Native == nil {
			notAlone++
			continue
		}
		got := answers[i]
		if got.State != view.GraphQLCompared {
			unreadAlone++
			t.Logf("%s: unread %+v", p.After, got.Unread)
			continue
		}
		if len(got.Changes) > 0 {
			changed++
		}
		if !compare(p.After, got, p.Native) {
			differ++
		}
		for _, k := range p.Native {
			kind, _, _ := strings.Cut(k, "|")
			if strings.Contains(kind, "ADDED") && !strings.HasPrefix(kind, "REQUIRED") || kind == "ARG_DEFAULT_VALUE_CHANGE" {
				dangerous++
				continue
			}
			breaking++
			kinds[kind]++
			bySubject[p.Subject]++
		}
	}
	t.Logf("pairs %d, not alone %d, unread %d, changed %d, differ %d, breaking %d, dangerous %d, kinds %v, subjects %v",
		len(pairs), notAlone, unreadAlone, changed, differ, breaking, dangerous, kinds, bySubject)
	if changed < 100 || breaking < 200 || len(kinds) < 6 || dangerous < 20 || len(bySubject) < 3 || unreadAlone != 0 {
		t.Error("the bar is not met")
	}
	for subject, n := range bySubject {
		if 2*n > breaking {
			t.Errorf("%s holds %d of %d breaking changes, over half", subject, n, breaking)
		}
	}
}
