package main

import (
	"context"
	"errors"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type readerFunc func(context.Context, lang.File) (lang.Result, error)

func (f readerFunc) Extract(ctx context.Context, input lang.File) (lang.Result, error) {
	return f(ctx, input)
}

func TestNativeRefusalPreservesExtractionErrorsAndOtherSides(t *testing.T) {
	const rejected = "def broken(\n"
	const accepted = "def ok():\n    return 1\n"
	calls := 0
	reader := readerFunc(func(_ context.Context, item lang.File) (lang.Result, error) {
		calls++
		if string(item.Src) == rejected {
			return lang.Result{}, errors.New("synthetic reader refusal")
		}
		return lang.Result{Dialect: "python"}, nil
	})
	input := witness{Subject: "alpha", Path: "sample.py", Before: side{Src: []byte(rejected), Refused: true, Unusable: true},
		After: side{Src: []byte(accepted)}}
	result := fresh()
	consume(context.Background(), reader, input, &result)
	got := result.RefusalsBySubject["alpha"]
	if calls != 2 || result.NativeReadRefusals != 1 || result.Files != 0 || got.Before != 1 || got.After != 0 ||
		got.Files != 1 || got.ExtractErrorsBefore != 1 || got.ExtractErrorsAfter != 0 || got.FilesWithExtractErrors != 1 || got.FilesWithEntries != 0 || got.Entries != 0 || len(result.Defects) != 0 {
		t.Fatalf("wrong H4 accounting: reads=%d %+v %+v", calls, result, got)
	}
}
