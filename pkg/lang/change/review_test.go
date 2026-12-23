package change_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func graphOf(t *testing.T, files map[string]string) *compose.Graph {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	for name, body := range files {
		if err := root.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	_, graph, err := compose.Load(context.Background(), root, compose.LoadOptions{ReadOptions: compose.ReadOptions{
		Kinds: compose.Kinds{Deps: true}, Reader: reader,
		Limits: compose.Limits{Entries: 100, Files: 100, Bytes: 1 << 20, FileBytes: 1 << 20},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func TestReviewTreesJoinsReviewAndGraphDiff(t *testing.T) {
	review := view.ReviewInput{OldLabel: "a", NewLabel: "b"}
	old := graphOf(t, map[string]string{"a.py": "x = 1\n", "b.py": "y = 1\n"})
	new := graphOf(t, map[string]string{"a.py": "import b\n", "b.py": "y = 1\n"})
	got, err := change.ReviewTrees(change.Trees{Review: review, Old: old, New: new})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.ReviewDoc, view.Review(review)) {
		t.Error("the review is not view.Review's")
	}
	want, err := compose.DiffGraphs(old, new)
	if err != nil {
		t.Fatal(err)
	}
	if got.Graph.Unknown != "" || got.Graph.GraphDelta == nil || !reflect.DeepEqual(*got.Graph.GraphDelta, want) || len(want.Arcs) == 0 {
		t.Errorf("graph = %+v, want %+v", got.Graph, want)
	}
}

// A graph that was not built is unknown with its reason, never no change.
func TestReviewTreesUnreadGraphIsUnknown(t *testing.T) {
	graph := graphOf(t, map[string]string{"a.py": "x = 1\n"})
	for _, c := range []struct {
		in   change.Trees
		want string
	}{
		{change.Trees{New: graph, GraphUnknown: "unreadable"}, `{"unknown":"unreadable"}`},
		{change.Trees{Old: graph}, `{"unknown":"not-read"}`},
		{change.Trees{Old: graph, New: graph, GraphUnknown: "canceled"}, `{"unknown":"canceled"}`},
	} {
		got, err := change.ReviewTrees(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if raw, _ := json.Marshal(got.Graph); string(raw) != c.want {
			t.Errorf("graph = %s, want %s", raw, c.want)
		}
	}
}
