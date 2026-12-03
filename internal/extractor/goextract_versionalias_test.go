package extractor_test

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B2 (#362): a module's major-version suffix (".../semver/v3") and a
// gopkg.in version suffix ("gopkg.in/yaml.v3") are not the package name, so
// a call through an explicit alias of such a path is qualified by the name
// the path assumes once the suffix is dropped (as goimports does), matching
// the unaliased form of the same call.
const versionAliasFixture = `package app

import (
	semver "github.com/Masterminds/semver/v3"
	yaml "gopkg.in/yaml.v3"
)

func Parse(s string) { semver.NewVersion(s) }

func Dump(v any) { yaml.Marshal(v) }

func Ref() any { return semver.NewVersion }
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
	} {
		calls := callsOf(t, nodes, fn)
		if !slices.Contains(calls, want) {
			t.Errorf("%s.Calls = %v, want %q", fn, calls, want)
		}
		for _, bad := range []string{"v3.NewVersion", "yaml.v3.Marshal"} {
			if slices.Contains(calls, bad) {
				t.Errorf("%s.Calls = %v: records the version suffix %q as the package", fn, calls, bad)
			}
		}
	}
}
