package view

// reviewsBlockDialect reports whether delta compares a tool document by the line blocks of its entries. A
// Dockerfile is not listed by review.
func reviewsBlockDialect(dialect string) bool {
	switch dialect {
	case "docker-compose", "github-actions", "taskfile", "kubernetes", "terraform":
		return true
	default:
		return false
	}
}

// reviewBlockEntries lists the delta entries of a tool document. No property reads them, since what has no entry
// is not shown to be kept. What delta reads unknown names the path with delta's reason, and a change outside every
// block is a residual.
func (st *reviewState) reviewBlockEntries(path string, before, after ReviewRead) {
	doc := st.doc
	delta := Delta(path, before.Result, after.Result, Sources{Before: before.Source, After: after.Source})
	if len(delta.Entries) != 0 {
		doc.Symbols.Files = append(doc.Symbols.Files, ReviewSymbolFile{Path: path, Entries: delta.Entries})
	}
	// Delta records no residual for a refused side that holds no symbol, so the reason is read from the sides.
	refused := before.Result.SyntaxErrorCount > 0 || after.Result.SyntaxErrorCount > 0
	if refused {
		doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{path, "syntax-errors"})
	}
	for _, r := range delta.Residuals {
		if r.Record != "symbol" && r.Reason != "outside-blocks" {
			continue
		}
		n := st.residual[r.Reason]
		st.residual[r.Reason] = [2]int{n[0] + r.Before, n[1] + r.After}
		if r.Record == "symbol" && !(refused && r.Reason == "syntax-errors") {
			doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{path, r.Reason})
		}
	}
}
