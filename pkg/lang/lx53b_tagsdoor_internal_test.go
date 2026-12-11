package lang

import (
	"context"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// LX-53b N-D2: a reader whose door engine is the tags engine (the Dockerfile
// reader) relays the tree-sitter door's own syntax report in its document
// result, so the count the reader keeps for the withheld dialect is the
// door's. The door's report is read here straight from a tags extractor of
// the same dialect, with the syntax report the only thing asked for.
func TestTagsDoorDocSyntaxIsTheDoorsReport(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	door, err := extractor.NewTSExtractor("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	defer door.Close()
	for _, tc := range []struct {
		path, src string
		flagged   bool
	}{
		{"Dockerfile", "FROM alpine\nRUN [\"unterminated\n", true},
		{"clean/Dockerfile", "FROM alpine\nRUN true\n", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			src := []byte(tc.src)
			ex, err := r.route(context.Background(), tc.path, File{Path: tc.path, Src: src})
			if err != nil {
				t.Fatal(err)
			}
			engine, ok := ex.Extractor.(interface{ DoorEngine() string })
			if !ok || engine.DoorEngine() != "tags" || ex.Doc == nil {
				t.Fatalf("not the tags door with a document result: %T, doc %v", ex.Extractor, ex.Doc != nil)
			}
			_, out, why, err := door.ExtractDoor(serviceID, tc.path, src, extractor.DoorWant{Syntax: true})
			if err != nil || why != "" || out.Syntax.Positions == nil {
				t.Fatalf("the door's own read: why %q, err %v, report %+v", why, err, out.Syntax)
			}
			if (out.Syntax.Count > 0) != tc.flagged {
				t.Fatalf("fixture: the door counts %d", out.Syntax.Count)
			}
			if !reflect.DeepEqual(ex.Doc.Syntax, out.Syntax) {
				t.Fatalf("Doc.Syntax %+v, the door's report %+v", ex.Doc.Syntax, out.Syntax)
			}
			if got := treeSitterDoorSyntax(ex); !reflect.DeepEqual(got, out.Syntax) {
				t.Fatalf("the reader keeps %+v, the door's report %+v", got, out.Syntax)
			}
			res, err := r.Extract(context.Background(), File{Path: tc.path, Src: src})
			if err != nil || res.SyntaxErrorCount != out.Syntax.Count || res.SyntaxErrors != nil {
				t.Fatalf("Result count %d positions %v (err %v), the door's count %d", res.SyntaxErrorCount, res.SyntaxErrors, err, out.Syntax.Count)
			}
		})
	}
}
