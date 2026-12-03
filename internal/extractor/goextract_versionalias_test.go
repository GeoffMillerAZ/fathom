package extractor_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B2 (#362): a module's major-version suffix (".../semver/v3") and a
// gopkg.in version suffix ("gopkg.in/yaml.v3") are not the package name, so
// a call through an explicit alias of such a path is qualified by the name
// the path assumes once the suffix is dropped, matching the unaliased form of
// the same call. Go modules put a major-version suffix in a path only from
// v2 up, so a last segment "v0" or "v1" is a package directory of its own
// (".../meta/v1" is package v1) and keeps its name.
const versionAliasFixture = `package app

import (
	semver "github.com/Masterminds/semver/v3"
	yaml "gopkg.in/yaml.v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/api/core/v1"
)

func Parse(s string) { semver.NewVersion(s) }

func Dump(v any) { yaml.Marshal(v) }

func Ref() any { return semver.NewVersion }

func F() { metav1.Now() }

func G() { v1.ResourceList(nil) }

func H() { metav1.Now().Format() }
`

func TestGoExtractor_VersionSuffixAliasQualifier(t *testing.T) {
	nodes, err := extractor.NewGoExtractor().Extract("svc", "app.go", []byte(versionAliasFixture))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	for fn, want := range map[string]string{
		"Parse": "semver.NewVersion",
		"Dump":  "yaml.Marshal",
		"Ref":   "semver.NewVersion",
		"F":     "v1.Now",
		"G":     "v1.ResourceList",
		"H":     "v1.Now",
	} {
		calls := callsOf(t, nodes, fn)
		if !slices.Contains(calls, want) {
			t.Errorf("%s.Calls = %v, want %q", fn, calls, want)
		}
		for _, bad := range []string{"v3.NewVersion", "yaml.v3.Marshal", "meta.Now", "core.ResourceList"} {
			if slices.Contains(calls, bad) {
				t.Errorf("%s.Calls = %v: records %q, the wrong package qualifier", fn, calls, bad)
			}
		}
	}
	// The chained method call keeps the v1 qualifier on its receiver text.
	for _, c := range callsOf(t, nodes, "H") {
		if strings.HasSuffix(c, ".Format") && !strings.HasPrefix(c, "v1.") {
			t.Errorf("H.Calls has %q, want the receiver qualified by v1.", c)
		}
		if strings.HasPrefix(c, "meta.") {
			t.Errorf("H.Calls has %q, qualified by the segment before v1", c)
		}
	}
	t.Logf("H.Calls = %v", callsOf(t, nodes, "H"))
}
