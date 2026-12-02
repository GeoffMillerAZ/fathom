package core

import "sort"

// SourceRange locates a half-open range in the bytes of a source file.
// StartByte and EndByte are zero-based offsets and identify the range.
// Lines and columns are one-based, with columns counted in UTF-8 bytes.
// The start is inclusive and the end exclusive in both representations.
// Display coordinates use uint64 so EOF can be one past the largest int.
type SourceRange struct {
	StartByte int    `json:"start_byte"`
	EndByte   int    `json:"end_byte"`
	Line      uint64 `json:"line"`
	Col       uint64 `json:"col"`
	EndLine   uint64 `json:"end_line"`
	EndCol    uint64 `json:"end_col"`
}

// SourceIndex derives positions from byte offsets in one source file.
// Its zero value describes an empty source.
type SourceIndex struct {
	size       int
	lineStarts []int
}

// NewSourceIndex records line starts at the byte after every LF.
// It retains offsets only. Every byte before an LF, including a CR or
// part of a byte order mark, occupies a column on that line.
func NewSourceIndex(source []byte) SourceIndex {
	index := SourceIndex{size: len(source)}
	for offset, b := range source {
		if b == '\n' {
			index.lineStarts = append(index.lineStarts, offset+1)
		}
	}
	return index
}

// Range returns the positions corresponding to start and end. An empty range
// is valid, including at EOF. It returns false for offsets outside the source
// or an end before the start.
func (index SourceIndex) Range(start, end int) (SourceRange, bool) {
	if start < 0 || end < start || end > index.size {
		return SourceRange{}, false
	}
	line, col := index.position(start)
	endLine, endCol := index.position(end)
	return SourceRange{
		StartByte: start, EndByte: end,
		Line: line, Col: col, EndLine: endLine, EndCol: endCol,
	}, true
}

func (index SourceIndex) position(offset int) (uint64, uint64) {
	line := sort.Search(len(index.lineStarts), func(i int) bool {
		return index.lineStarts[i] > offset
	})
	start := 0
	if line != 0 {
		start = index.lineStarts[line-1]
	}
	return uint64(line) + 1, uint64(offset-start) + 1
}
