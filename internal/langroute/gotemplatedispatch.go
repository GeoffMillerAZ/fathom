package langroute

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// goTemplateDispatch claims a Go template: .gotmpl and .gohtml always, .tmpl
// and .html only with a Go action in them. A file under a chart's templates/
// directory is Helm's, never this reader's.
func (r *Router) goTemplateDispatch(relPath string, content []byte, idx *SiblingIndex) (extractor.Extractor, bool) {
	switch filepath.Ext(relPath) {
	case ".gotmpl", ".gohtml":
	case ".tmpl", ".html":
		if !extractor.HasGoAction(content) {
			return nil, false
		}
	default:
		return nil, false
	}
	slash := filepath.ToSlash(relPath)
	if (strings.Contains(slash, "/templates/") || strings.HasPrefix(slash, "templates/")) && idx.hasChartAncestor(path.Dir(slash)) {
		return nil, false
	}
	return r.goTemplate, true
}

// byExt is the extractor of an extension. .gotmpl and .gohtml are in the table
// for the language registry. One that goTemplateDispatch refused is a Helm
// chart's, so the table does not give it to this reader.
func (r *Router) byExt(ext string) (extractor.Extractor, bool) {
	e, ok := r.exts[ext]
	if ok && e == r.goTemplate {
		return nil, false
	}
	return e, ok
}
