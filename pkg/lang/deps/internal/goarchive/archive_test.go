package goarchive_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"golang.org/x/mod/module"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goarchive"
)

func TestGoArchiveWireMatchesAdmission(t *testing.T) {
	data, err := os.ReadFile("../../../../../schema/dependency-edges/schema.cue")
	if err != nil {
		t.Fatal(err)
	}
	ctx := cuecontext.New()
	schema := ctx.CompileBytes(data).LookupPath(cue.ParsePath("#Edge"))
	check := func(path, version string) {
		t.Helper()
		target := "go:" + path
		edge := map[string]any{
			"from": "app.go", "raw": "", "line": 1,
			"to": target, "version": version, "kind": "import",
			"resolution": "external", "provenance": "builtin",
		}
		if url, reason := deps.ReadPackageURL(target, version); url != "" {
			edge["package_url"] = url
		} else {
			edge["package_withheld"] = reason
		}
		err := schema.Unify(ctx.Encode(edge)).Validate(cue.Concrete(true))
		if got, want := err == nil, goarchive.AdmitsTarget(target, version); got != want {
			t.Errorf("wire admission for %q at %q = %v, want %v (CUE: %v)", target, version, got, want, err)
		}
	}

	for _, component := range []string{
		"p", "a.b-c_d", "-p", "p-", ".p", "p.", "p__q", "a~1.txt", "p++",
		"aux.txt", "CoM1.txt", "a/con/p", "lpt0", "vendor", "vendor/p",
		"Vendor/p", "internal/p", "a//p", "p/é",
	} {
		path := "lib.test/m/" + component
		check(path, "legacy-pin")
		check("lib.test/m+"+path, "v1.0.0")
	}
	for _, path := range []string{
		"lib.test", "lib.test/m", "lib.test/m/v0", "lib.test/m/v1",
		"lib.test/m/v2", "lib.test/m/v02", "lib.test/m/v1.2", "lib.test/m/v10",
		"gopkg.in", "gopkg.in/yaml", "gopkg.in/yaml.v0", "gopkg.in/yaml.v0-unstable",
		"gopkg.in/yaml.v1-unstable", "gopkg.in/yaml.v2", "gopkg.in/yaml.v2-unstable",
		"gopkg.in/x.v01", "con.test/m",
	} {
		for _, version := range []string{
			"v0.0.0", "v0.0.0-20161208181325-20d25e280405",
			"v1", "v1.2.3", "v1.2.3-0", "v1.2.3-01", "v1.2.3-01a.3",
			"v1.2.3+build", "v01.2.3", "v2.3.0", "v2.3.0+incompatible", "v10.0.0",
		} {
			check(path+"+"+path+"/p", version)
		}
	}
	check("lib.test/m+lib.test/m", "v1.0.0")
	check("lib.test/m+lib.test/more/p", "v1.0.0")
	check("lib.test/m+lib.test/m/p+lib.test/m/q", "v1.0.0")
}

func TestGoArchivePathProjectionMatchesPortableChecks(t *testing.T) {
	// The original closed grammar adds a host and segment shape and a vendor
	// rule to x/mod's import path check. Compare the wire-projectable regex
	// exclusions with that check on the name families it can still affect.
	for _, name := range []string{"CON", "PRN", "AUX", "NUL", "COM", "LPT", "vendor", "Vendor", "p"} {
		names := []string{name}
		for _, suffix := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10"} {
			names = append(names, name+suffix)
		}
		for _, spelling := range names {
			for _, form := range []string{spelling, strings.ToLower(spelling), spelling + ".txt", spelling + "-txt"} {
				for _, path := range []string{strings.ToLower(form) + ".test/m", "lib.test/" + form, "lib.test/" + form + "/p"} {
					parts := strings.Split(path, "/")
					want := module.CheckImportPath(path) == nil && !slices.Contains(parts[:len(parts)-1], "vendor")
					if got := goarchive.AdmitsImport(path); got != want {
						t.Errorf("archive path admission for %q = %v, want %v", path, got, want)
					}
				}
			}
		}
	}
}
