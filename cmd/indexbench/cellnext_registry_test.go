package main

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The on-disk table has explicit overrides. The default reader also
// exposes dialects backed entirely by the shared capability defaults.
func TestEveryReadableDialectInExactlyOneBand(t *testing.T) {
	_, bands := loadCellFixtures(t)
	byDialect := make(map[string][]string)
	for _, band := range bands.Bands {
		for _, id := range band.Dialects {
			byDialect[id] = append(byDialect[id], band.ID)
		}
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	n := 0
	for _, d := range reader.CapabilityMatrix().Dialects {
		if !d.Readable {
			continue
		}
		n++
		if len(byDialect[d.ID]) != 1 {
			t.Errorf("readable dialect %s occurs in %d bands", d.ID, len(byDialect[d.ID]))
		}
	}
	if n == 0 {
		t.Fatal("no readable dialects")
	}
}
