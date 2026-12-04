package extractor

// DocSpan is the comment block, or the docstring, its dialect's rule binds to
// one node (LX-6, the F15-R4 rule): its first and last source line, both 0
// when none binds or the engine cannot say. It is a door-only output
// (DoorOut.DocSpans), indexed like the returned nodes, and never stored.
type DocSpan struct {
	Line, EndLine int
}
