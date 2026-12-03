package deps_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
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

// A pack file whose read passed its deadline was never parsed: the dependency
// reader states a read limit for it, never a parse error.
func TestPackAbandonedReadIsAReadLimit(t *testing.T) {
	e := &blockingRows{release: make(chan struct{})}
	match := lang.Match{ID: "row-spec", Kind: "tooling", Extensions: []string{".row"}, Kinds: map[string]string{"RowDef": "function"}}
	parser, err := lang.New(lang.WithDialects(packFS()), lang.WithExtractor(match, e),
		lang.WithLimits(lang.Limits{ReadDeadline: 5 * time.Millisecond}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		e.once.Do(func() { close(e.release) })
		_ = parser.Close()
	})
	reader, err := deps.New(deps.WithPack(parser, "task-spec", map[string]deps.Kind{"loads": deps.KindImport}))
	if err != nil {
		t.Fatal(err)
	}
	src := []byte("block\n")
	in := deps.Input{Path: "app/a.row", Dialect: "task-spec"}
	file, err := reader.ReadFile(t.Context(), fstest.MapFS{in.Path: {Data: src}}, in, src)
	if err != nil {
		t.Fatal(err)
	}
	var codes []deps.UnknownCode
	for _, u := range file.Unknowns {
		codes = append(codes, u.Code)
		if u.Code == deps.UnknownParseError {
			t.Errorf("an abandoned read is stated as a parse error: %+v", file.Unknowns)
		}
	}
	readLimit := false
	for _, u := range file.Unknowns {
		readLimit = readLimit || u.Code == deps.UnknownReadLimit
	}
	if !readLimit || file.Complete {
		t.Fatalf("an abandoned read states no read limit: %v %+v", codes, file)
	}
}
