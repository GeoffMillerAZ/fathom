package view

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/iotest"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestLX4TreeOrderAndLimits(t *testing.T) {
	tree := fstest.MapFS{
		".git/index":  {Data: []byte("ignored")},
		"z.go":        {Data: []byte("package z\n")},
		"nested/b.go": {Data: []byte("package b\n")},
		"a.go":        {Data: []byte("package a\n")},
		"alias":       {Mode: fs.ModeSymlink, Data: []byte("a.go")},
	}
	read := func(_ context.Context, f lang.File) (*lang.Result, error) {
		if !reflect.DeepEqual(f.Siblings, []string{"a.go", "nested/b.go", "z.go"}) {
			t.Errorf("siblings: %v", f.Siblings)
		}
		return &lang.Result{Dialect: "go", Notes: []string{string(f.Src)}}, nil
	}
	one := ReadTree(context.Background(), tree, TreeOptions{Workers: 1, Read: read})
	many := ReadTree(context.Background(), reverseTreeFS{tree}, TreeOptions{Workers: 4, Read: read})
	a, err := json.Marshal(one)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(many)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("worker or directory order changed the report\n%s\n%s (%v)", a, b, err)
	}
	if one.FilesRead != 3 || !reflect.DeepEqual(one.Skipped, []TreeSkip{
		{Path: ".git", Reason: "vcs-metadata", Subtree: true},
		{Path: "alias", Reason: "not-regular"},
	}) {
		t.Fatalf("tree: %+v", one)
	}
	for _, tc := range []struct {
		name string
		opts TreeOptions
		want []TreeSkip
		read int
	}{
		{"files", TreeOptions{MaxFiles: 1}, []TreeSkip{{Path: "nested/b.go", Reason: "file-limit"}, {Path: "z.go", Reason: "file-limit"}}, 1},
		{"bytes", TreeOptions{MaxBytes: 11}, []TreeSkip{{Path: "nested/b.go", Reason: "byte-limit"}, {Path: "z.go", Reason: "byte-limit"}}, 1},
		{"file size", TreeOptions{MaxFileBytes: 5}, []TreeSkip{{Path: "a.go", Reason: "file-byte-limit"}, {Path: "nested/b.go", Reason: "file-byte-limit"}, {Path: "z.go", Reason: "file-byte-limit"}}, 0},
		{"inventory", TreeOptions{MaxEntries: 3}, []TreeSkip{{Path: ".", Reason: "inventory-limit", Subtree: true}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Read = read
			report := ReadTree(context.Background(), tree, tc.opts)
			if report.FilesRead != tc.read {
				t.Errorf("files read %d, want %d", report.FilesRead, tc.read)
			}
			for _, want := range tc.want {
				if !slices.Contains(report.Skipped, want) {
					t.Errorf("missing skip %+v in %+v", want, report.Skipped)
				}
			}
		})
	}
}

func TestLX4TreeDeadlineDisclosesUnfinishedPaths(t *testing.T) {
	tree := fstest.MapFS{"a.go": {Data: []byte("package a")}, "b.go": {Data: []byte("package b")}}
	release := make(chan struct{})
	defer close(release)
	report := ReadTree(context.Background(), tree, TreeOptions{
		Workers: 1, Timeout: 100 * time.Millisecond,
		Read: func(context.Context, lang.File) (*lang.Result, error) {
			<-release
			return &lang.Result{}, nil
		},
	})
	if report.FilesRead != 0 || !reflect.DeepEqual(report.Skipped, []TreeSkip{
		{Path: "a.go", Reason: "time-limit"}, {Path: "b.go", Reason: "time-limit"},
	}) {
		t.Fatalf("deadline did not disclose both paths: %+v", report)
	}
}

func TestLX4TreeDefaultReaderUsesSourceResults(t *testing.T) {
	tree := fstest.MapFS{"pkg/a.go": {Data: []byte("package example\nfunc Decorate() {}\n")}}
	got := ReadTree(context.Background(), tree, TreeOptions{})
	if got.FilesRead != 1 || len(got.Skipped) != 0 || len(got.Files) != 1 ||
		!slices.ContainsFunc(got.Files[0].Result.Symbols, func(sym lang.Symbol) bool {
			return strings.HasSuffix(sym.Key, ".Decorate")
		}) {
		t.Fatalf("default tree reader: %+v", got)
	}
}

type reverseTreeFS struct{ fs.FS }

func (r reverseTreeFS) Open(name string) (fs.File, error) {
	f, err := r.FS.Open(name)
	if d, ok := f.(fs.ReadDirFile); ok {
		return reverseTreeDir{d}, err
	}
	return f, err
}

type reverseTreeDir struct{ fs.ReadDirFile }

func (r reverseTreeDir) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := r.ReadDirFile.ReadDir(n)
	slices.Reverse(entries)
	return entries, err
}

func TestLX4TreeByteBudgetChargesDiscardedReads(t *testing.T) {
	budget := treeByteBudget{remaining: 11, perFile: 4}
	grown := strings.NewReader("abcdef")
	if data, err := budget.read(t.Context(), grown); data != nil || !errors.Is(err, errTreeFileBytes) ||
		budget.remaining != 6 || grown.Len() != 1 {
		t.Fatalf("growing file: %q, %v, budget %d, unread %d", data, err, budget.remaining, grown.Len())
	}

	broken := errors.New("read failed")
	partial := io.MultiReader(strings.NewReader("ab"), iotest.ErrReader(broken))
	if data, err := budget.read(t.Context(), partial); data != nil || !errors.Is(err, broken) || budget.remaining != 4 {
		t.Fatalf("partial read: %q, %v, budget %d", data, err, budget.remaining)
	}

	next := strings.NewReader("12345")
	if data, err := budget.read(t.Context(), next); data != nil || !errors.Is(err, errTreeBytes) ||
		budget.remaining != 0 || next.Len() != 1 {
		t.Fatalf("tree cap: %q, %v, budget %d, unread %d", data, err, budget.remaining, next.Len())
	}

	budget.remaining = 4
	if data, err := budget.read(t.Context(), strings.NewReader("1234")); data != nil || !errors.Is(err, errTreeBytes) || budget.remaining != 0 {
		t.Fatalf("exact fit: %q, %v, budget %d", data, err, budget.remaining)
	}
}

func TestLX4TreeWorkerPoolIsBounded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tree := fstest.MapFS{"a.go": {}, "b.go": {}, "c.go": {}}
	started := make(chan string, len(tree))
	release := make(chan struct{}, len(tree))
	defer close(release)
	done := make(chan TreeResult, 1)
	go func() {
		done <- ReadTree(ctx, tree, TreeOptions{Workers: 2, Read: func(ctx context.Context, file lang.File) (*lang.Result, error) {
			started <- file.Path
			select {
			case <-release:
				return &lang.Result{}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}})
	}()
	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("two workers did not reach the extraction barrier")
		}
	}
	select {
	case name := <-started:
		t.Fatalf("a third worker started extraction for %q", name)
	case <-time.After(50 * time.Millisecond):
	}
	select {
	case report := <-done:
		t.Fatalf("tree completed before releasing the workers: %+v", report)
	default:
	}
	release <- struct{}{}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("queued work did not start after a worker finished")
	}
	for range 2 {
		release <- struct{}{}
	}
	if report := <-done; report.FilesRead != len(tree) || len(report.Skipped) != 0 {
		t.Fatalf("worker pool result: %+v", report)
	}
}

type gatedTreeFS struct {
	fs.FS
	entered, release chan struct{}
}

func (g gatedTreeFS) Open(name string) (fs.File, error) {
	close(g.entered)
	<-g.release
	return g.FS.Open(name)
}

func TestLX4TreeAbandonsBlockedInventoryOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fsys := gatedTreeFS{fstest.MapFS{"a.go": {}}, make(chan struct{}), make(chan struct{})}
	defer close(fsys.release)
	done := make(chan TreeResult, 1)
	go func() { done <- ReadTree(ctx, fsys, TreeOptions{}) }()
	select {
	case <-fsys.entered:
	case <-time.After(time.Second):
		t.Fatal("the bounded read did not enter inventory")
	}
	cancel()
	select {
	case got := <-done:
		want := []TreeSkip{{Path: ".", Reason: "time-limit", Subtree: true}}
		if !reflect.DeepEqual(got.Skipped, want) {
			t.Fatalf("inventory cancellation: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("the read waited for the blocked filesystem past cancellation")
	}
}

func TestLX4TreeReportsEveryPathInAnOversizedBatch(t *testing.T) {
	const total, admitted, eligible = 600, 32, 60
	src := []byte("0123456789abcdef")
	tree := make(fstest.MapFS, total)
	for i := 0; i < total; i++ {
		tree[fmt.Sprintf("source/%03d.go", i)] = &fstest.MapFile{Data: src}
	}
	out := ReadTree(context.Background(), tree, TreeOptions{
		Workers: 4, MaxFiles: eligible, MaxBytes: int64(admitted*len(src) + 1),
		Read: func(context.Context, lang.File) (*lang.Result, error) { return &lang.Result{}, nil },
	})
	if out.FilesRead != admitted || len(out.Files) != total || len(out.Skipped) != total-admitted {
		t.Fatalf("read %d of %d with %d skipped", out.FilesRead, len(out.Files), len(out.Skipped))
	}
	for position, skip := range out.Skipped {
		i := position + admitted
		reason := "file-limit"
		if i < eligible {
			reason = "byte-limit"
		}
		want := TreeSkip{Path: fmt.Sprintf("source/%03d.go", i), Reason: reason}
		if skip != want || out.Files[i].Path != want.Path || out.Files[i].Err != want.Reason {
			t.Fatalf("skip %d: got %+v, want %+v", i, skip, want)
		}
	}
}

type boundaryTreeFS struct {
	fs.FS
	openFile func(fs.File) fs.File
	statFile func()
	opened   chan struct{}
}

func (f boundaryTreeFS) Stat(name string) (fs.FileInfo, error) {
	if name == "a.go" && f.statFile != nil {
		f.statFile()
	}
	return fs.Stat(f.FS, name)
}

func (f boundaryTreeFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if name != "a.go" || err != nil {
		return file, err
	}
	if f.opened != nil {
		close(f.opened)
	}
	if f.openFile != nil {
		file = f.openFile(file)
	}
	return file, nil
}

type boundaryTreeFile struct {
	fs.File
	read func([]byte) (int, error)
}

func (f boundaryTreeFile) Read(buf []byte) (int, error) { return f.read(buf) }

func TestLX4TreeExhaustedBudgetRequiresObservedEOF(t *testing.T) {
	for _, tc := range []struct {
		name      string
		last      error
		maxBytes  int64
		want      string
		wantCalls int
	}{
		{"terminal beyond budget", nil, 1, "byte-limit", 1},
		{"terminal inside budget", nil, 2, "unreadable", 2},
		{"EOF with last byte", io.EOF, 1, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			fsys := boundaryTreeFS{
				FS: fstest.MapFS{"a.go": {Data: []byte("x")}},
				openFile: func(file fs.File) fs.File {
					return boundaryTreeFile{File: file, read: func(buf []byte) (int, error) {
						calls++
						if calls == 1 {
							buf[0] = 'x'
							return 1, tc.last
						}
						return 0, errors.New("terminal error")
					}}
				},
			}
			got := ReadTree(t.Context(), fsys, TreeOptions{
				MaxBytes: tc.maxBytes,
				Read: func(_ context.Context, _ lang.File) (*lang.Result, error) {
					return &lang.Result{}, nil
				},
			})
			if calls != tc.wantCalls {
				t.Fatalf("read calls %d, want %d", calls, tc.wantCalls)
			}
			if tc.want == "" {
				if got.FilesRead != 1 || len(got.Skipped) != 0 {
					t.Fatalf("observed EOF was not accepted: %+v", got)
				}
			} else if got.FilesRead != 0 || !reflect.DeepEqual(got.Skipped, []TreeSkip{{Path: "a.go", Reason: tc.want}}) {
				t.Fatalf("unproved EOF was accepted: %+v", got)
			}
		})
	}
}

func TestLX4TreeStopsAfterCanceledMetadata(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered, release, opened := make(chan struct{}), make(chan struct{}), make(chan struct{})
	fsys := boundaryTreeFS{
		FS: fstest.MapFS{"a.go": {Data: []byte("x")}},
		statFile: func() {
			close(entered)
			<-release
		},
		opened: opened,
	}
	opts := TreeOptions{Read: func(context.Context, lang.File) (*lang.Result, error) {
		return &lang.Result{}, nil
	}}
	finished := make(chan struct{})
	go func() {
		readTreeJobs(ctx, fsys, opts.limits(), []string{"a.go"}, func() (treeReader[lang.Result], func(), error) {
			return openLanguageReader(opts.Read)
		}, func(treeReply[lang.Result]) {})
		close(finished)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("metadata operation never started")
	}
	cancel()
	close(release)
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("worker did not finish")
	}
	select {
	case <-opened:
		t.Fatal("opened a file after metadata returned to a canceled worker")
	default:
	}
}
