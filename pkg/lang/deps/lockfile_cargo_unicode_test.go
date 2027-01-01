package deps

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"unicode"
)

// The reference bytes come from Unicode 17.0.0 DerivedCoreProperties.txt,
// SHA-256 24c7fed1195c482faaefd5c1e7eb821c5ee1fb6de07ecdbaa64b56a99da22c08.
// For each code point set bit 0 for XID_Start plus '_' and bit 1 for
// XID_Continue plus '-'. A Unicode upgrade needs a new comparison.
func TestCargoUnicodeClasses(t *testing.T) {
	mask := make([]byte, unicode.MaxRune+1)
	for i := range mask {
		if cargoNameRune(rune(i), true) {
			mask[i] |= 1
		}
		if cargoNameRune(rune(i), false) {
			mask[i] |= 2
		}
	}
	const want = "20f2d782943585f55853d2496c0589ed0657a8a415f1e49c315b17aa75e1f298"
	if got := fmt.Sprintf("%x", sha256.Sum256(mask)); got != want {
		t.Fatalf("Cargo package characters differ from Unicode 17, got %s", got)
	}
}
