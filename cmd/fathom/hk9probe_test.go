package main

import (
	"os"
	"testing"
)

// TestHK9RedProbe is the HK-9 red probe (do not merge): it fails on GitHub
// Actions only, so one CI part turns red while the local pre-push gate stays
// green.
func TestHK9RedProbe(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		t.Fatal("HK-9 red probe: a failing test in cmd/fathom (the shards job)")
	}
}
