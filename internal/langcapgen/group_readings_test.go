package langcapgen

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// LP2-202: every cell and view entry the row changed, with the reading it
// rests on. A not-applicable cell rests on a format rule, so it has no reading.
func TestGroupReadingsAreRecorded(t *testing.T) {
	const (
		platform   = "docs/bench/readings/library-platform/"
		excellence = "docs/bench/readings/library-excellence/"
	)
	root := os.DirFS("../..")
	b, err := Generate(root)
	if err != nil {
		t.Fatal(err)
	}
	out, err := decodeTable(b)
	if err != nil {
		t.Fatal(err)
	}
	cells := []struct{ dialects, fact, state, reading string }{
		{"java", "check", "proven", platform + "lp2-193-java-syntax-replay.md"},
		{"kotlin", "check", "ceiling", platform + "lp2-191-language-syntax-replay.md"},
		{"php", "check", "partial", platform + "lp2-191-language-syntax-replay.md"},
		{"ruby", "check", "proven", platform + "lp2-191-language-syntax-replay.md"},
		{"gitlab-ci", "check", "proven", platform + "lp2-198-yaml-syntax-replay.md"},
		{"openapi ansible", "check", "partial", platform + "lp2-198-yaml-syntax-replay.md"},
		{"kotlin ruby", "signature", "partial", platform + "lp2-189-ruby-php-signatures.md"},
		{"java", "fingerprint", "proven", platform + "lp2-182-java-delta.md"},
		{"kotlin", "fingerprint", "proven", platform + "lp2-192-kotlin-delta.md"},
		{"php", "fingerprint", "proven", platform + "lp2-199-php-delta.md"},
		{"csharp", "fingerprint", "partial", platform + "lp2-184-csharp-delta.md"},
		{"java", "deps", "partial", excellence + "lx-65-java-unique-declaration.md"},
		{"terraform", "links", "partial", platform + "lp2-46d-terraform-modules.md"},
		{"terraform", "links", "partial", platform + "lp2-173-terraform-name-links.md"},
		{"taskfile", "links", "partial", platform + "lp2-179-taskfile-order.md"},
		{"kotlin php ruby", "links", "not-applicable", ""},
		{"kotlin php ruby", "inputs", "not-applicable", ""},
		{"gitlab-ci openapi ansible makefile taskfile kyverno gatekeeper argo flux crossplane prometheus alertmanager otel-collector nginx envoy traefik", "module", "not-applicable", ""},
		{"kyverno gatekeeper argo flux crossplane", "deps", "not-applicable", ""},
		// Both formats can carry documentation, so only a grader is missing.
		{"openapi makefile", "docspan", "unmeasured", ""},
		{"gitlab-ci ansible", "signature", "not-applicable", ""},
		{"gitlab-ci ansible", "fingerprint", "not-applicable", ""},
	}
	for _, c := range cells {
		for _, id := range strings.Fields(c.dialects) {
			i := slices.IndexFunc(out.Dialects[id], func(f fact) bool { return f.Name == c.fact })
			if i < 0 {
				t.Fatalf("%s has no %s fact", id, c.fact)
			}
			f := out.Dialects[id][i]
			if f.State != c.state {
				t.Errorf("%s %s is %s, want %s", id, c.fact, f.State, c.state)
			}
			if c.reading == "" {
				continue
			}
			if !slices.ContainsFunc(f.Evidence, func(e citation) bool { return e.Path == c.reading }) {
				t.Errorf("%s %s does not cite %s", id, c.fact, c.reading)
			}
			for _, e := range f.Evidence {
				if _, err := fs.Stat(root, e.Path); err != nil {
					t.Errorf("%s %s: %v", id, c.fact, err)
				}
			}
		}
	}
	// A view that a moved cell would lift without a reading stays unmeasured.
	for dialect, views := range map[string]string{
		"ansible": "delta", "gitlab-ci": "delta", "kotlin": "sbom", "php": "sbom", "ruby": "sbom",
		"java": "closure cycles paths facts pathrefs needs",
	} {
		for _, view := range strings.Fields(views) {
			if got := out.FinalViewState(dialect, view); got != "unmeasured" {
				t.Errorf("%s %s is %s, want unmeasured", dialect, view, got)
			}
		}
	}
	for _, v := range []struct{ dialect, view, reading string }{
		{"java", "delta", "lp2-182-java-delta.md"},
		{"java", "review", "lp2-182-java-delta.md"},
		{"kotlin", "delta", "lp2-192-kotlin-delta.md"},
		{"kotlin", "review", "lp2-192-kotlin-delta.md"},
		{"php", "delta", "lp2-199-php-delta.md"},
		{"php", "review", "lp2-199-php-delta.md"},
		{"csharp", "occurrences", "lp2-194-csharp-occurrences.md"},
		{"c", "occurrences", "lp2-200-cfamily-occurrences.md"},
		{"cpp", "occurrences", "lp2-200-cfamily-occurrences.md"},
	} {
		i := slices.IndexFunc(out.ViewEvidence[v.dialect], func(e viewEvidence) bool { return e.View == v.view })
		if i < 0 {
			t.Errorf("%s %s has no view evidence", v.dialect, v.view)
			continue
		}
		e := out.ViewEvidence[v.dialect][i]
		if e.Reading != platform+v.reading || e.Cap != "" {
			t.Errorf("%s %s cites %s with cap %q", v.dialect, v.view, e.Reading, e.Cap)
		}
		want := "proven"
		if v.dialect == "java" && v.view == "review" {
			want = "partial" // review composes deps, which LX-65 holds at partial
		}
		if v.view == "review" && v.dialect != "java" {
			want = "unmeasured" // review composes deps and resources, which have no reading
		}
		if got := out.FinalViewState(v.dialect, v.view); got != want {
			t.Errorf("%s %s is %s, want %s", v.dialect, v.view, got, want)
		}
	}
}
