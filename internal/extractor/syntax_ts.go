package extractor

import "github.com/geoffmilleraz/fathom/internal/extractor/tsengine"

func tsSyntax(p *tsengine.Parser, tree *tsengine.Tree, source []byte) (SyntaxReport, error) {
	const cacheKey = "syntax-positions"
	q, ok := p.Cached(cacheKey).(*tsengine.Query)
	if !ok {
		var err error
		q, err = p.CompileQuery(tsErrorQuery)
		if err != nil {
			return SyntaxReport{}, err
		}
		q.CaptureNodeTypes()
		p.SetCached(cacheKey, q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return SyntaxReport{}, err
	}
	report := cleanSyntax()
	for _, match := range matches {
		for _, capture := range match.Captures {
			if len(report.Positions) >= maxSyntaxPositions {
				report.Count++
				continue
			}
			start := min(int(capture.Node.StartByte), len(source))
			end := max(start, min(int(capture.Node.EndByte)-1, len(source)))
			line, column := syntaxPoint(source, start)
			endLine, _ := syntaxPoint(source, end)
			position := SyntaxPosition{Line: line, Column: column, EndLine: endLine, Kind: "error"}
			if capture.Type != "ERROR" {
				position.Kind, position.Expected = "missing", capture.Type
			}
			report.add(position)
		}
	}
	return report, nil
}
