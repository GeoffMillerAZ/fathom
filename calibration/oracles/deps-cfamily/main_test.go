package main

import (
	"reflect"
	"testing"
)

func TestParseDepthOne(t *testing.T) {
	out := []byte(`# 1 "src/p.c"
# 1 "<built-in>" 1
# 1 "<built-in>" 3
# 388 "<built-in>" 3
# 1 "<command line>" 1
# 1 "<built-in>" 2
# 1 "src/p.c" 2
# 1 "/stubs/missing.h" 1 3
# 2 "src/p.c" 2
# 1 "src/a.h" 1
# 1 "src/nested.h" 1
# 2 "src/a.h" 2
# 4 "src/p.c" 2
# 1 "/usr/include/stdio.h" 1 3 4
# 5 "src/p.c" 2
`)
	want := []Include{{Resume: 2}, {Resume: 4, Target: "src/a.h"}, {Resume: 5}}
	if got := parse(out, "src/p.c"); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if subjectPath("./a.h") != "a.h" || subjectPath("../x.h") != "" || stubbable("../x.h") || !stubbable("curl/curl.h") {
		t.Fatal("path helpers")
	}
}
