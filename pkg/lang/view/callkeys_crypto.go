package view

import (
	"slices"
	"strconv"
	"strings"
)

const (
	cryptoFamily = "crypto"
	// maxKeySize bounds a printed key size in bits. A larger integer is not a key size.
	maxKeySize = 1 << 16
)

// classifyCryptoArgument reads the one argument a crypto row names: an algorithm name or a key size.
// It prints only a name of the closed list, in the list's spelling, or a size. A size row's
// algorithm is fixed by its callee.
func classifyCryptoArgument(arg callArg, found bool, row callRow, algorithms []string) (class, algorithm string, size int) {
	if row.Form == "size" {
		algorithm = row.Algorithm
	}
	switch {
	case !found:
		return CallKeyUnresolved, algorithm, 0
	case !arg.literal && !arg.constant && arg.number == "":
		return CallKeyComputed, algorithm, 0
	case row.Form == "size":
		if n, err := strconv.ParseInt(arg.number, 0, 64); err == nil && n > 0 && n <= maxKeySize {
			return CallKeyLiteral, algorithm, int(n)
		}
	case arg.literal:
		if at := slices.Index(algorithms, strings.ToLower(arg.value)); at >= 0 {
			return CallKeyLiteral, algorithms[at], 0
		}
	}
	return CallKeyWithheld, algorithm, 0
}
