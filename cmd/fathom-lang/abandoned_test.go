package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// blockingRows reads a file whose text starts with "block" by waiting until
// released, ignoring its context the way a stuck parser does.
type blockingRows struct {
	once    sync.Once
	release chan struct{}
}

func (e *blockingRows) Extract(_ context.Context, f lang.File) (lang.Extracted, error) {
	if strings.HasPrefix(string(f.Src), "block") {
		<-e.release
	}
	return lang.Extracted{}, nil
}

// The links and inventory verbs list an abandoned file under skipped with its
// own reason, and the tree read reads incomplete.
func TestTreeReadListsAnAbandonedFileWithItsReason(t *testing.T) {
	e := &blockingRows{release: make(chan struct{})}
	match := lang.Match{ID: "row-spec", Kind: "tooling", Extensions: []string{".row"}, Kinds: map[string]string{"RowDef": "function"}}
	r, err := lang.New(lang.WithExtractor(match, e), lang.WithLimits(lang.Limits{ReadDeadline: 5 * time.Millisecond}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		e.once.Do(func() { close(e.release) })
		r.Close()
	})
	res, err := r.Extract(context.Background(), lang.File{Path: "a.row", Src: []byte("block\n")})
	if err != nil || !res.Incomplete {
		t.Fatalf("the read was not abandoned: %+v %v", res, err)
	}
	got, reason := linkReadReason(fileResult{Path: "a.row", Result: &res}, nil)
	if got == nil || reason != lang.SkipDeadline {
		t.Fatalf("an abandoned file is listed as %q (result %v), want read-deadline", reason, got)
	}
	if err := treeReadExit(t.Context(), []linkSkip{{Path: "a.row", Reason: reason}}, "tree read incomplete"); err == nil {
		t.Fatal("a tree read with an abandoned file reads complete")
	}
}
