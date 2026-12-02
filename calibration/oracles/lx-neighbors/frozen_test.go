package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestCensusFrozen recomputes the committed census from the subjects' indexes
// and checkouts (opt-in: LX45_CENSUS names a file of "<language> <subject
// spec>" lines, the spec as -subject takes it) and requires the committed
// JSON byte for byte.
func TestCensusFrozen(t *testing.T) {
	spec := os.Getenv("LX45_CENSUS")
	if spec == "" {
		t.Skip("LX45_CENSUS unset: the census reads subject checkouts and SCIP indexes kept outside the repository")
	}
	f, err := os.Open(spec)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	subs := map[string][]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) == 2 {
			subs[fs[0]] = append(subs[fs[0]], fs[1])
		}
	}
	langs := make([]string, 0, len(subs))
	for l := range subs {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, l := range langs {
		r, err := run(l, subs[l])
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		if err := write(&got, r); err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "bench", "readings", "library-excellence", "lx-45-census-"+l+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), want) {
			t.Errorf("%s: the census differs from the committed reading", l)
		}
	}
}

// The census is a pure function of the index and the source: two runs agree.
func TestCensusDeterministic(t *testing.T) {
	r1, r2 := Reading{Language: "go"}, Reading{Language: "go"}
	for _, r := range []*Reading{&r1, &r2} {
		r.Subjects = []Subject{{Counts: Counts{NNative: 7, NSame: 2, NImp: 3}}, {Counts: Counts{NNative: 5, NSame: 1}}}
		r.finish()
	}
	var a, b bytes.Buffer
	_ = write(&a, r1)
	_ = write(&b, r2)
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("two runs differ")
	}
}
