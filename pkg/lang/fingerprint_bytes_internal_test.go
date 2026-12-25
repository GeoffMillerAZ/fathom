package lang

import (
	"slices"
	"testing"
)

func TestFingerprintBytesDialects(t *testing.T) {
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var got []string
	for _, d := range reader.Dialects() {
		if reader.byteTier(d.ID) {
			got = append(got, d.ID)
		}
	}
	if want := []string{"css", "html", "jenkinsfile", "php", "rego"}; !slices.Equal(got, want) {
		t.Errorf("byte tier dialects %v, want %v", got, want)
	}
}
