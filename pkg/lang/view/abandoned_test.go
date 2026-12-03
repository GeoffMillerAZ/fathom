package view

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// blockingExtractor reads a file whose text starts with "block" by waiting
// until released, ignoring its context the way a stuck parser does; any other
// file reads as one symbol.
type blockingExtractor struct {
	once    sync.Once
	release chan struct{}
}

func (e *blockingExtractor) Extract(_ context.Context, f lang.File) (lang.Extracted, error) {
	if strings.HasPrefix(string(f.Src), "block") {
		<-e.release
	}
	return lang.Extracted{Symbols: []lang.Symbol{{Name: "S", Package: "p", Kind: "RowDef", Line: 1, Tier: "verified"}}}, nil
}

// abandoningReader is a Reader whose read of a "block" file passes a 5ms
// deadline and is abandoned.
func abandoningReader(t *testing.T) *lang.Reader {
	t.Helper()
	e := &blockingExtractor{release: make(chan struct{})}
	match := lang.Match{ID: "row-spec", Kind: "tooling", Extensions: []string{".row"}, Kinds: map[string]string{"RowDef": "function"}}
	r, err := lang.New(lang.WithLimits(lang.Limits{ReadDeadline: 5 * time.Millisecond}), lang.WithExtractor(match, e))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		e.once.Do(func() { close(e.release) })
		r.Close()
	})
	return r
}

// abandonedResult is a real abandoned read's Result.
func abandonedResult(t *testing.T) lang.Result {
	t.Helper()
	res, err := abandoningReader(t).Extract(context.Background(), lang.File{Path: "a.row", Src: []byte("block\n")})
	if err != nil || !res.Incomplete || len(res.Notes) != 1 || !strings.HasPrefix(res.Notes[0], "read-deadline:") {
		t.Fatalf("the read was not abandoned: %+v %v", res, err)
	}
	return res
}

// ReadTree accounts for an abandoned file in its skipped list with its own
// reason, keeps its result and counts it as a result returned. Only a.row goes
// through the abandoning Reader: b.row is answered directly, so no assertion
// depends on a read finishing inside the 5ms deadline or on a free read slot
// (with one processor, or under load, a second Reader read would be skipped
// busy while the abandoned one is held).
func TestReadTreeAccountsForAnAbandonedReadWithItsReason(t *testing.T) {
	r := abandoningReader(t)
	fsys := fstest.MapFS{"a.row": {Data: []byte("block\n")}, "b.row": {Data: []byte("ok\n")}}
	got := ReadTree(context.Background(), fsys, TreeOptions{Workers: 1, Read: func(ctx context.Context, f lang.File) (*lang.Result, error) {
		if f.Path != "a.row" {
			return &lang.Result{Dialect: "row-spec", Level: "L1"}, nil
		}
		res, err := r.Extract(ctx, f)
		return &res, err
	}})
	if len(got.Skipped) != 1 || got.Skipped[0] != (TreeSkip{Path: "a.row", Reason: lang.SkipDeadline}) {
		t.Fatalf("the abandoned file is not skipped with its reason: %+v", got.Skipped)
	}
	if got.FilesRead != 2 || len(got.Files) != 2 || got.Files[0].Path != "a.row" || got.Files[0].Result.Skipped != lang.SkipDeadline || !got.Files[0].Result.Incomplete {
		t.Fatalf("the abandoned file's result: %+v", got)
	}
}

// A kubernetes reference whose target could sit in an abandoned YAML file reads
// unknown, unreadable: the abandoned file is a dropped document, never silence.
func TestKubernetesReferenceIntoAnAbandonedFileReadsUnreadable(t *testing.T) {
	statefulSet := k8sGraphFile("statefulset.yaml", "set", "StatefulSet", "team", "set", "apps", "v1",
		k8sGraphFact("k8s.reference.spec.serviceName", "statefulset-service", 6),
		k8sGraphFact("k8s.reference.spec.serviceName.target.name", "peer", 6),
	)
	service := FileResult{Path: "service.yaml", Result: abandonedResult(t)}
	got := Links([]FileResult{statefulSet, service})
	if len(got) != 1 || got[0].To != nil || got[0].Status != "unknown" || got[0].Reason != "unreadable" {
		t.Fatalf("a reference into an abandoned file: %+v", got)
	}
}

// A compose include of an abandoned file reads unreadable.
func TestComposeIncludeOfAnAbandonedFileReadsUnreadable(t *testing.T) {
	file := FileResult{Path: "other.yaml", Result: abandonedResult(t)}
	end, reason := composeIncludeTarget([]FileResult{file})
	if end != nil || reason != "unreadable" {
		t.Fatalf("an abandoned include target: %v %q", end, reason)
	}
}

// Outline and Rows carry the abandoned read's skip reason.
func TestOutlineAndRowsCarryTheAbandonedReason(t *testing.T) {
	res := abandonedResult(t)
	doc := Outline("a.row", res, OutlineOptions{})
	if doc.Skipped != lang.SkipDeadline || !doc.Incomplete {
		t.Fatalf("outline of an abandoned read: %+v", doc)
	}
	if text := doc.Text(); !strings.Contains(text, " incomplete skipped=read-deadline") {
		t.Fatalf("outline text of an abandoned read: %q", text)
	}
	rows := Rows("a.row", "", res)
	if len(rows) == 0 || rows[0].File.Skipped != lang.SkipDeadline || !rows[0].File.Incomplete {
		t.Fatalf("file row of an abandoned read: %+v", rows)
	}
}

// An Index over an abandoned read is incomplete and answers nothing.
func TestIndexOverAnAbandonedReadIsIncomplete(t *testing.T) {
	ix := NewIndex(abandonedResult(t))
	if !ix.incomplete || len(ix.syms) != 0 {
		t.Fatalf("an index over an abandoned read: %+v", ix)
	}
}
