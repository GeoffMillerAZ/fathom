package main

import (
	"os"
	"testing"
)

// TestWriteParserBombs writes the parser bombs under FATHOM_BOMB_DIR for the LP2-39 throughput harness
// (calibration/oracles/lang-library/lp2-39). It does nothing when the variable is not set.
func TestWriteParserBombs(t *testing.T) {
	dir := os.Getenv("FATHOM_BOMB_DIR")
	if dir == "" {
		t.Skip("FATHOM_BOMB_DIR is not set")
	}
	for name, src := range parserBombs() {
		write(t, dir, name, src)
	}
}
