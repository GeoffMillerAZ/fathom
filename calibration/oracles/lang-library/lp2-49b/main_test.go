package main

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestClassifyRejectsOtherNameAndVersion(t *testing.T) {
	for _, c := range []struct {
		url    string
		native []string
		want   string
	}{
		{"pkg:cargo/a@1.0.0", []string{"a@1.0.0"}, agree},
		{"pkg:cargo/a@1.0.0", []string{"a@1.0.1"}, disagree},
		{"pkg:cargo/a@1.0.0", []string{"b@1.0.0"}, disagree},
		{"pkg:cargo/a@1.0.0", []string{"a@1.0.0", "a@2.0.0"}, disagree},
		{"pkg:cargo/a@1.0.0", []string{}, disagree},
		{"pkg:cargo/a@1.0.0", nil, unread},
		{"pkg:golang/example.com/m@v1.0.0%2Bincompatible#p", []string{"example.com/m@v1.0.0+incompatible"}, agree},
		{"pkg:golang/example.com/M@v1.0.0", []string{"example.com/m@v1.0.0"}, disagree},
		{"pkg:npm/%40s/name@1.0.0#sub", []string{"@s/Name@1.0.0"}, agree},
	} {
		if got := classify(c.url, c.native); got != c.want {
			t.Errorf("classify(%q, %v) = %s, want %s", c.url, c.native, got, c.want)
		}
	}
}

func TestGradePackageIdentity(t *testing.T) {
	packed, err := os.Open("record.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	z, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}
	var rec record
	if err := json.NewDecoder(z).Decode(&rec); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		t.Fatal(err)
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		t.Fatal(err)
	}
	// An ecosystem below the bar has no URL from the reader now, so the recorded
	// one stands for it. Every other URL is read again and graded as read.
	_, _, unmet := grade(rec)
	for i, r := range rec.Reads {
		if !slices.ContainsFunc(subjects, func(x subject) bool { return x.Name == r.Subject }) {
			t.Errorf("read of an unpinned subject %s", r.Subject)
		}
		eco, _, _ := strings.Cut(r.To, ":")
		url, withheld := deps.ReadPackageURL(r.To, r.Version)
		if slices.Contains(unmet, eco) {
			if url != "" || withheld != "ecosystem-unmeasured" {
				t.Errorf("%s %s: reader prints %q, %q for an unmeasured ecosystem", r.To, r.Version, url, withheld)
			}
			continue
		}
		if url != r.URL {
			t.Errorf("%s %s %s@%s: reader prints %q, record holds %q", r.Subject, r.File, r.To, r.Version, url, r.URL)
		}
		rec.Reads[i].URL = url
	}
	verdict, table, unmet := grade(rec)
	reading, err := os.ReadFile("../../../../docs/bench/readings/library-platform/lp2-49b-package-identity.md")
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(reading), "\n")
	if want := "LP2-49b verdict: " + verdict; first != want {
		t.Errorf("reading starts %q, the record grades %q", first, want)
	}
	for _, eco := range unmet {
		if !strings.Contains(string(reading), "`"+eco+"` is `ecosystem-unmeasured`") {
			t.Errorf("reading does not name %s as unmeasured", eco)
		}
	}
	if !strings.Contains(string(reading), table) {
		t.Errorf("reading does not hold the graded tables:\n%s", table)
	}
	if verdict != "PASS" {
		t.Errorf("verdict %s\n%s", verdict, table)
	}
}
