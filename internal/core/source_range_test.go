package core

import (
	"math"
	"testing"
)

func TestSourceRangeRepresentsExclusiveEOFAtMaxInt(t *testing.T) {
	index := SourceIndex{size: math.MaxInt}
	got, ok := index.Range(0, math.MaxInt)
	wantEndCol := uint64(math.MaxInt) + 1
	if !ok || got.StartByte != 0 || got.EndByte != math.MaxInt ||
		got.Line != 1 || got.Col != 1 || got.EndLine != 1 || got.EndCol <= 0 ||
		uint64(got.EndCol) != wantEndCol {
		t.Fatalf("largest supported range = %+v (%t), want end column %d", got, ok, wantEndCol)
	}
}
