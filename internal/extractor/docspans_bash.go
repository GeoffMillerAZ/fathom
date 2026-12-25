package extractor

import "bytes"

// bashDocRule is the shell rule: the comment block of a function is the unbroken
// run of full comment lines that ends on the line above it. It runs no query:
// the comments are those of the command reader, which follows bash where the
// grammar loses a comment. A heredoc line that starts with # is none.
var bashDocRule = &tsDocRule{form: docFormAny}

// bindBashDocs sets each function's span to its comment block. A function with
// code before it on its line reads 0, and so does every function of a script the
// command reader did not prove.
func bindBashDocs(spans []DocSpan, defs []*tsDef, src []byte, text docText) {
	p := newBashParser(src)
	if bytes.IndexByte(src, 0) >= 0 {
		return
	}
	if report, unknown := p.script(); unknown != "" || report.Count > 0 {
		return
	}
	full := map[int]bool{}
	for at := range p.comments {
		line, col := text.pos(uint32(at))
		shebang := at == 0 && bytes.HasPrefix(src, []byte("#!"))
		if !shebang && len(bytes.TrimSpace(text.lines[line-1][:col-1])) == 0 && !text.continued(line) {
			full[line] = true
		}
	}
	for i, d := range defs {
		if !d.callable {
			continue
		}
		line, col := text.pos(d.start)
		if len(bytes.TrimSpace(text.lines[line-1][:col-1])) != 0 {
			continue
		}
		first := line
		for full[first-1] {
			first--
		}
		if first < line {
			spans[i] = DocSpan{Line: first, EndLine: line - 1}
		}
	}
}

// continued reports whether the line above joins this one: it ends in an odd
// number of backslashes and is not itself a comment.
func (t docText) continued(line int) bool {
	if line < 2 {
		return false
	}
	above := t.lines[line-2]
	slashes := len(above) - len(bytes.TrimRight(above, `\`))
	return slashes%2 == 1 && !bytes.HasPrefix(bytes.TrimSpace(above), []byte("#"))
}
