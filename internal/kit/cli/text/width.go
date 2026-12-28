// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"sort"
	"strings"
	"unicode/utf8"
)

type propertyRange struct {
	first, last rune
	property    uint32
}

func property(r rune, ranges []propertyRange) uint32 {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].last >= r })
	if i < len(ranges) && ranges[i].first <= r {
		return ranges[i].property
	}
	return 0
}

// Grapheme properties follow the bit order in the source Unicode table.
const (
	gbCR uint32 = 1 << iota
	gbControl
	gbExtend
	gbPictograph
	gbConsonant
	gbIndicExtend
	gbLinker
	gbL
	gbLF
	gbLV
	gbLVT
	gbPrepend
	gbRegional
	gbSpacing
	gbT
	gbV
	gbZWJ
)

func graphemeProperty(r rune) uint32 {
	if r >= ' ' && r <= '~' {
		return 0
	}
	if r >= 0xac00 && r <= 0xd7a3 {
		if (r-0xac00)%28 == 0 {
			return gbLV
		}
		return gbLVT
	}
	return property(r, graphemeRanges)
}

// cluster returns the byte length and display width of the first extended
// grapheme cluster. Segmentation follows UAX #29.
func cluster(s string) (int, int) {
	r, n := utf8.DecodeRuneInString(s)
	width := 1
	switch property(r, widthRanges) {
	case 1:
		width = 0
	case 2:
		width = 2
	}
	if strings.HasPrefix(s[n:], "\ufe0f") {
		width = 2
	}

	prev := graphemeProperty(r)
	lastBase := uint32(0)
	emojiJoin, consonant, linker := false, false, false
	regional := 0
	for n < len(s) {
		if prev&gbZWJ != 0 {
			emojiJoin = lastBase&gbPictograph != 0
		}
		if prev&gbExtend == 0 {
			lastBase = prev
		}
		switch {
		case prev&gbConsonant != 0:
			consonant, linker = true, false
		case prev&gbLinker != 0:
			linker = consonant
		case prev&gbIndicExtend == 0:
			consonant, linker = false, false
		}
		if prev&gbRegional != 0 {
			regional++
		} else {
			regional = 0
		}

		nextRune, size := utf8.DecodeRuneInString(s[n:])
		next := graphemeProperty(nextRune)
		switch {
		case prev&gbCR != 0 && next&gbLF != 0:
		case (prev|next)&(gbControl|gbCR|gbLF) != 0:
			return n, width
		case prev&gbL != 0 && next&(gbL|gbV|gbLV|gbLVT) != 0:
		case prev&(gbLV|gbV) != 0 && next&(gbV|gbT) != 0:
		case prev&(gbLVT|gbT) != 0 && next&gbT != 0:
		case next&(gbExtend|gbZWJ|gbSpacing) != 0 || prev&gbPrepend != 0:
		case linker && next&gbConsonant != 0:
		case emojiJoin && prev&gbZWJ != 0 && next&gbPictograph != 0:
		case regional%2 == 1 && next&gbRegional != 0:
		default:
			return n, width
		}
		n += size
		prev = next
	}
	return n, width
}

// StringWidth returns the number of terminal cells occupied by visible text.
func StringWidth(s string) int { return visibleWidth(Clean(s)) }

func visibleWidth(s string) int {
	width := 0
	for len(s) != 0 {
		n, cells := cluster(s)
		width += cells
		s = s[n:]
	}
	return width
}

func fittingPrefix(s string, width int) int {
	at := 0
	for at < len(s) {
		n, cells := cluster(s[at:])
		if cells > width {
			break
		}
		at += n
		width -= cells
	}
	return at
}

func shorten(s string, width int) string {
	if visibleWidth(s) <= width {
		return s
	}
	return s[:fittingPrefix(s, width-1)] + "…"
}
