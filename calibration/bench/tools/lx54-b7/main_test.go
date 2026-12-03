package main

import (
	"strings"
	"testing"
)

func TestCompareRepeatedKeyAndOffsets(t *testing.T) {
	d := declaration{"p.init", "func init() {}"}
	matching := "v1:sha256:" + strings.Repeat("a", 64)
	other := "v1:sha256:" + strings.Repeat("b", 64)
	before := catalog{
		d: {
			{"a.go", matching, matching, 32},
			{"a.go", matching, matching, 55},
		},
		{d.key, "func init() { f() }"}: {{"a.go", matching, matching, 13}},
	}
	after := catalog{
		d: {
			{"a.go", matching, matching, 32},
			{"b.go", matching, other, 63},
		},
		{"p.notInit", d.text}: {{"a.go", matching, matching, 41}},
	}
	if got, want := compare(before, after), (count{pairs: 3, sameOffset: 1, equal: 1, crossFile: 2, keys: 1}); got != want {
		t.Fatalf("pair accounting %+v, want %+v", got, want)
	}
}
