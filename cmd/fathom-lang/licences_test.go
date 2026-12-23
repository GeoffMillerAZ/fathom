package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerbTest(verbTest{
	Name:   "licences",
	Recipe: "licences",
	Cases: map[string]recipeCase{
		"licences": {0, "licences", "jsonl", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"row":"summary","spdx_list_version":`) || !strings.Contains(out, `"state":"none-written"`) {
				t.Errorf("licences: %s", out)
			}
		}},
	},
	Schemas: map[string][]verbShape{
		"licences": {
			{"File", append(jsonTags(licenceFileRow{}), jsonTags(view.LicenceFile{})...)},
			{"Expression", jsonTags(view.LicenceExpression{})},
			{"Manifest", jsonTags(view.ManifestLicence{})},
			{"Summary", jsonTags(licenceSummaryRow{})},
		},
	},
})

func TestLicences(t *testing.T) {
	root := t.TempDir()
	tag := "SPDX-License-" + "Identifier: "
	for name, body := range map[string]string{
		"a.go": "// " + tag + "MIT\n",
		"b.sh": "# " + tag + "private-words here\n",
		"c":    "plain\n",
		"d":    "\x00",

		"package.json": `{"license": "private-words"}`,
		"Cargo.toml":   "[package]\nlicense = \"Apache-2.0\"\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "licences", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validateRows(validator(t, "licences"), out); err != nil {
		t.Error(err)
	}
	for _, want := range []string{`"expression":"MIT"`, `"state":"custom"`, `"state":"none-written"`, `"reason":"binary"`, `"files_read":6`, `"manifest":{"state":"custom","line":1}`, `"manifest":{"expression":"Apache-2.0","state":"listed","line":2}`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s: %s", want, out)
		}
	}
	if strings.Contains(out, "private") {
		t.Errorf("withheld text left: %s", out)
	}
	if again, _, _ := runCmd(t, "licences", "-root", root); again != out {
		t.Error("not byte-equal on rerun")
	}
	if _, _, code := runCmd(t, "licences", "extra"); code != 2 {
		t.Error("an argument must be a usage error")
	}
}
