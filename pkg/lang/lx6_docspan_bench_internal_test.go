package lang

import (
	"context"
	"os"
	"testing"
)

// LX-6 K10: the cost of the Go doc binder. The read sub-benchmark is the whole Extract (parse, dialect read and
// bind); the bind sub-benchmark is bindGoDocs alone on the same result, so its share of a read is visible.
func BenchmarkGoDocSpanBind(b *testing.B) {
	src, err := os.ReadFile("../../internal/analysis/routes/laravel.go")
	if err != nil {
		b.Fatal(err)
	}
	r, err := New()
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close()
	f := File{Path: "laravel.go", Src: src}
	b.Run("read", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := r.Extract(context.Background(), f); err != nil {
				b.Fatal(err)
			}
		}
	})
	base, err := r.Extract(context.Background(), f)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("bind", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			res := base
			res.Symbols = append([]Symbol(nil), base.Symbols...)
			res.bindGoDocs(src)
		}
	})
}
