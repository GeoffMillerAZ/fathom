package extractor_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B32: a same-file link above the first heading belongs to no section.
func TestMarkdownLinkAboveFirstHeadingHasNoOwner(t *testing.T) {
	src := "<p align=\"center\"><a href=\"#usage\">Usage</a></p>\n\n## Install\n\nText.\n\n## Usage\n\nText.\n"
	res, err := extractor.NewMarkdownExtractor().ExtractDoc("svc", "README.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range res.Nodes {
		if len(n.Calls) != 0 {
			t.Errorf("%s calls %v; the link sits above every section", n.Name, n.Calls)
		}
	}
}
