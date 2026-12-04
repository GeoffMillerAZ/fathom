package extractor

import (
	"path/filepath"
	"testing"
)

// BenchmarkDocSpanDoor is the cost of the doc-span want on each doc-span
// engine's LX-6 fixture: the no-want door against the same read with
// DocSpans, and the call-lines door against call lines with DocSpans.
func BenchmarkDocSpanDoor(b *testing.B) {
	for _, fx := range lx6Fixture {
		e, err := NewTSExtractor(fx.dialect)
		if err != nil {
			b.Fatal(err)
		}
		src := readLX6Fixture(b, fx.path)
		path := filepath.Base(fx.path)
		for _, w := range []struct {
			name string
			want DoorWant
		}{
			{"nowant", DoorWant{}},
			{"docspans", DoorWant{DocSpans: true}},
			{"calllines", DoorWant{CallLines: true}},
			{"calllines+docspans", DoorWant{CallLines: true, DocSpans: true}},
		} {
			b.Run(fx.dialect+"/"+w.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, _, _, err := e.ExtractDoor("svc", path, src, w.want); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
		e.Close()
	}
}
