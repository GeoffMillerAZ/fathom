//go:build fathom_engineprobe

package lang

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// A whole-file failure that spends no budget carries no stop (T175-R4 c): a
// fault injected into every query run fails the read with a plain extractor
// error. Engine probe test build (-tags fathom_engineprobe).
func TestReaderNonBudgetFailureHasNoStop(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer tsengine.SetQueryRunHook(func(string) error { return errors.New("injected query fault") })()
	got, err := r.Extract(context.Background(), File{Path: "mod.py", Src: []byte("def f():\n    return 1\n")})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Incomplete || got.Stop != "" || len(got.Notes) == 0 || !strings.HasPrefix(got.Notes[0], "extractor error: ") {
		t.Fatalf("a non-budget failure: incomplete=%v stop=%q notes=%q", got.Incomplete, got.Stop, got.Notes)
	}
}
