package lang

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// addressFingerprintLen is how many hex characters of a signature
// fingerprint a disambiguator carries.
const addressFingerprintLen = 12

// disambiguatorTail matches a key that ends the way a disambiguator does.
var disambiguatorTail = regexp.MustCompile(`~([0-9a-f]{12}(\.[0-9]+)?|[0-9]+)$`)

// FormatSymbolAddress spells the symbol address
// <path>#<qualified-name>[~<disambiguator>]. The qualified name is a
// Symbol.Key. % is written %25 and # is written %23 in the path and the key,
// so the one bare # is the separator. A ~ in the key that would read as the
// start of a disambiguator is written %7E. An empty disambiguator is left out.
//
// An address is a location identity. It is not stable across moves or renames.
func FormatSymbolAddress(path, key, disambiguator string) string {
	esc := strings.NewReplacer("%", "%25", "#", "%23")
	key = esc.Replace(key)
	if loc := disambiguatorTail.FindStringIndex(key); loc != nil {
		key = key[:loc[0]] + "%7E" + key[loc[0]+1:]
	}
	out := esc.Replace(path) + "#" + key
	if disambiguator != "" {
		out += "~" + disambiguator
	}
	return out
}

// SymbolDisambiguators returns the disambiguator of each symbol of one file,
// in the order given. It is the first 12 hex characters of the signature
// fingerprint, followed by .<n> when several symbols of one key share that
// prefix. A symbol with no fingerprint reads empty, or the ordinal alone when
// several symbols of its key have none. Ordinals count from 1 by line, then by
// the order given. So a disambiguator depends only on the symbols that share
// its key and fingerprint.
func SymbolDisambiguators(symbols []Symbol) []string {
	type group struct{ key, print string }
	prints := make([]string, len(symbols))
	groups := map[group]int{}
	order := make([]int, len(symbols))
	for i, s := range symbols {
		h := s.SignatureFingerprint[strings.LastIndexByte(s.SignatureFingerprint, ':')+1:]
		if len(h) >= addressFingerprintLen {
			prints[i] = h[:addressFingerprintLen]
		}
		groups[group{s.Key, prints[i]}]++
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(symbols[a].Line, symbols[b].Line) })
	out := make([]string, len(symbols))
	seen := map[group]int{}
	for _, i := range order {
		g := group{symbols[i].Key, prints[i]}
		seen[g]++
		switch n := strconv.Itoa(seen[g]); {
		case groups[g] < 2:
			out[i] = g.print
		case g.print == "":
			out[i] = n
		default:
			out[i] = g.print + "." + n
		}
	}
	return out
}

// SymbolAddresses returns the address of each symbol of the file at path, in
// the order given. A symbol with no Key has no address and reads "". The
// symbols must be all of the file's: a partial list can leave out a twin.
func SymbolAddresses(path string, symbols []Symbol) []string {
	out := SymbolDisambiguators(symbols)
	for i, s := range symbols {
		if s.Key == "" {
			out[i] = ""
			continue
		}
		out[i] = FormatSymbolAddress(path, s.Key, out[i])
	}
	return out
}
