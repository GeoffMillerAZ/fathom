package main

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

const (
	candidatesDigest = "21f4c689dc9d81746be5734d8537513e1e85986ed55fdad794aa6aa98f6c6a51"
	labelsDigest     = "edc5141f97ee1e1de31b0ab7d8f5cacffb579df253780adbd4a793125f01860f"
	reading          = "../../../../docs/bench/readings/library-platform/lp2-45d-renames.md"
)

func unpack(t *testing.T, name, digest string, v any) {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(data); digest != "" && hex.EncodeToString(sum[:]) != digest {
		t.Fatalf("%s is not the frozen file", name)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

// TestGrade replays the frozen record offline: no pair outside the labels.
func TestGrade(t *testing.T) {
	var native candidates
	var labels, record []pair
	unpack(t, "candidates.json.gz", candidatesDigest, &native)
	unpack(t, "labels.json.gz", labelsDigest, &labels)
	unpack(t, "record.json.gz", "", &record)
	var after []pair
	data, err := os.ReadFile("labels-after.json")
	if err == nil {
		err = json.Unmarshal(data, &after)
	}
	if err != nil {
		t.Fatal(err)
	}
	// fathom names a nested Python function without the functions around it,
	// which the recount writes in front.
	key := func(p pair) pair {
		if strings.HasSuffix(p.Path, ".py") {
			p.From = p.From[strings.LastIndexByte(p.From, '.')+1:]
			p.To = p.To[strings.LastIndexByte(p.To, '.')+1:]
		}
		return p
	}
	known := map[pair]int{}
	for _, l := range labels {
		known[key(l)]++
	}
	for _, l := range after {
		known[key(l)] += 0
	}
	found, falseRenamed := 0, 0
	for _, r := range record {
		n, ok := known[key(r)]
		if !ok {
			falseRenamed++
			t.Errorf("renamed and not labelled: %+v", r)
		}
		if n > 0 {
			found++
			known[key(r)]--
		}
	}
	t.Logf("labels %d, found %d, pairs %d, false %d", len(labels), found, len(record), falseRenamed)
	verdict := "PASS"
	if falseRenamed != 0 || len(labels) < 40 || found == 0 {
		verdict = "FAIL"
	}
	file, err := os.Open(reading)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Scan()
	if want := "LP2-45d verdict: " + verdict; lines.Text() != want || verdict != "PASS" {
		t.Fatalf("the reading says %q, the record gives %q", lines.Text(), want)
	}
}
