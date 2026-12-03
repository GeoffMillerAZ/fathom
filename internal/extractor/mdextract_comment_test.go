package extractor_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B33: an HTML comment renders nothing, so an anchor inside it is no link.
func TestMarkdownCommentedAnchorIsNoLink(t *testing.T) {
	src := "# Project\n\n<!-- <a href=\"legacy.md\">Legacy</a> -->\n\nText <!-- <a href=\"old.md\">x</a> --> here.\n\n" +
		"<!--\n<a href=\"multi.md\">m</a>\n-->\n\n<!-- c --> <a href=\"live.md\">Live</a>\n"
	res, err := extractor.NewMarkdownExtractor().ExtractDoc("svc", "README.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range res.CrossFile {
		got = append(got, c.Raw)
	}
	if len(got) != 1 || got[0] != "live.md" {
		t.Errorf("cross-file links = %v, want only live.md", got)
	}
}
