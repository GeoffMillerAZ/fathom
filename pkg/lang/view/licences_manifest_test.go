package view_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestReadManifestLicences(t *testing.T) {
	files := map[string]string{
		"a/package.json": "{\n  \"name\": \"a\",\n  \"license\": \"(mit OR Apache-2.0)\"\n}\n",
		"b/package.json": `{"license": "private-words"}`,
		"c/package.json": `{"license": "UNLICENSED"}`,
		"d/package.json": `{"license": "SEE LICENSE IN private-words"}`,
		"e/package.json": `{"licenses": [{"type": "MIT"}]}`,
		"f/package.json": `{"license": {"type": "MIT"}}`,
		"g/package.json": `{"name": "g"}`,
		"h/package.json": `{`,

		"w/Cargo.toml": "[workspace]\nmembers = [\"crates/*\"]\nexclude = [\"crates/out\"]\n" +
			"[workspace.package]\nlicense = \"MIT\"\nlicense-file = \"private-words\"\n",
		"w/crates/one/Cargo.toml":  "[package]\nname = \"one\"\nlicense.workspace = true\n[dependencies]\ndep = { path = \"../../dep\" }\n",
		"w/crates/two/Cargo.toml":  "[package]\nname = \"two\"\nlicense = { workspace = true }\n",
		"w/crates/out/Cargo.toml":  "[package]\nname = \"out\"\nlicense.workspace = true\n",
		"w/crates/file/Cargo.toml": "[package]\nname = \"file\"\nlicense-file.workspace = true\n",
		"w/dep/Cargo.toml":         "[package]\nname = \"dep\"\nlicense.workspace = true\n",
		"w/stray/Cargo.toml":       "[package]\nname = \"stray\"\nlicense.workspace = true\n",
		"w/named/Cargo.toml":       "[package]\nname = \"named\"\nworkspace = \"../../x\"\nlicense.workspace = true\n",
		"x/Cargo.toml":             "[workspace]\n[workspace.package]\nlicense = \"private-words\"\n",
		"s/Cargo.toml":             "[package]\nname = \"s\"\nlicense = \"MIT/Apache-2.0\"\n",
		"t/Cargo.toml":             "[package]\nname = \"t\"\nlicense = \"private-words/MIT\"\n",
		"u/Cargo.toml":             "[package]\nname = \"u\"\nlicense-file = \"private-words\"\n",
		"v/Cargo.toml":             "[package]\nname = \"v\"\n",
		"y/Cargo.toml":             "[package]\nname = \"y\"\nlicense.workspace = true\n",

		"old/Cargo.toml":                          "[project]\nname='old'\nversion='0.1.0'\nlicense='MIT'\n",
		"dual/Cargo.toml":                         "[project]\nname='dual'\nversion='0.1.0'\nlicense='MIT/Apache-2.0'\n",
		"custom/Cargo.toml":                       "[project]\nname='custom'\nversion='0.1.0'\nlicense='MIT/private-words'\n",
		"combo/Cargo.toml":                        "[package]\nname='combo'\nlicense='MIT OR ISC/Apache-2.0'\n",
		"byfile/Cargo.toml":                       "[project]\nname='byfile'\nversion='0.1.0'\nlicense-file='private-words'\n",
		"empty/Cargo.toml":                        "[project]\nname='empty'\nversion='0.1.0'\n",
		"both/Cargo.toml":                         "[project]\nname='old'\nversion='0.1.0'\nlicense='MIT'\n[package]\nname='new'\nversion='0.2.0'\nlicense='BSD-3-Clause'\n",
		"modern/Cargo.toml":                       "[project]\nname='edition'\nversion='0.1.0'\nedition='2024'\nlicense='MIT'\n",
		"deep/Cargo.toml":                         "[workspace]\nmembers=['crates/**/unit']\n[workspace.package]\nlicense='MIT'\n",
		"deep/crates/unit/Cargo.toml":             "[project]\nname='app0'\nversion='0.1.0'\nlicense.workspace=true\n",
		"deep/crates/nested/unit/Cargo.toml":      "[package]\nname='app1'\nversion='0.1.0'\nlicense.workspace=true\n",
		"deep/crates/nested/deep/unit/Cargo.toml": "[project]\nname='app2'\nversion='0.1.0'\nlicense.workspace=true\n",
		"inherited-edition/Cargo.toml":            "[project]\nname='edition'\nedition.workspace=true\nlicense='MIT'\n",
	}
	tree := fstest.MapFS{}
	for name, body := range files {
		tree[name] = &fstest.MapFile{Data: []byte(body)}
	}
	got := view.ReadLicences(context.Background(), tree, view.TreeOptions{})
	have := map[string]view.ManifestLicence{}
	for _, f := range got.Files {
		if f.Manifest != nil {
			have[f.Path] = *f.Manifest
		}
	}
	inherited := view.ManifestLicence{Expression: "MIT", State: "listed", Line: 3, FromPath: "w/Cargo.toml", FromLine: 5}
	dep := inherited
	deep := view.ManifestLicence{State: "listed", Expression: "MIT", Line: 4, FromPath: "deep/Cargo.toml", FromLine: 4}
	want := map[string]view.ManifestLicence{
		"y/Cargo.toml": {State: "unknown", Reason: "workspace-root-not-found", Line: 3},

		"old/Cargo.toml":                          {State: "listed", Expression: "MIT", Line: 4},
		"dual/Cargo.toml":                         {State: "legacy-form", Line: 4},
		"custom/Cargo.toml":                       {State: "custom", Line: 4},
		"combo/Cargo.toml":                        {State: "custom", Line: 3},
		"byfile/Cargo.toml":                       {State: "by-file", Line: 4},
		"empty/Cargo.toml":                        {State: "none-written"},
		"both/Cargo.toml":                         {State: "listed", Expression: "BSD-3-Clause", Line: 8},
		"modern/Cargo.toml":                       {State: "unknown", Reason: "unsupported-project-edition"},
		"deep/crates/unit/Cargo.toml":             deep,
		"deep/crates/nested/unit/Cargo.toml":      deep,
		"deep/crates/nested/deep/unit/Cargo.toml": deep,
		"a/package.json":                          {Expression: "MIT OR Apache-2.0", State: "listed", Line: 3},
		"b/package.json":                          {State: "custom", Line: 1},
		"c/package.json":                          {State: "legacy-form", Line: 1},
		"d/package.json":                          {State: "by-file", Line: 1},
		"e/package.json":                          {State: "legacy-form", Line: 1},
		"f/package.json":                          {State: "legacy-form", Line: 1},
		"g/package.json":                          {State: "none-written"},
		"h/package.json":                          {State: "unknown", Reason: "syntax-error"},
		"w/crates/one/Cargo.toml":                 inherited,
		"w/crates/two/Cargo.toml":                 inherited,
		"w/dep/Cargo.toml":                        dep,
		"w/crates/out/Cargo.toml":                 {State: "unknown", Reason: "workspace-root-not-found", Line: 3},
		"w/crates/file/Cargo.toml":                {State: "by-file", Line: 3, FromPath: "w/Cargo.toml", FromLine: 6},
		"w/stray/Cargo.toml":                      {State: "unknown", Reason: "not-a-workspace-member", Line: 3},
		"w/named/Cargo.toml":                      {State: "custom", Line: 4, FromPath: "x/Cargo.toml", FromLine: 3},
		"s/Cargo.toml":                            {State: "legacy-form", Line: 3},
		"t/Cargo.toml":                            {State: "custom", Line: 3},
		"u/Cargo.toml":                            {State: "by-file", Line: 3},
		"v/Cargo.toml":                            {State: "none-written"},
		"inherited-edition/Cargo.toml":            {State: "unknown", Reason: "unsupported-project-edition"},
	}
	for path, w := range want {
		if have[path] != w {
			t.Errorf("%s: %+v, want %+v", path, have[path], w)
		}
	}
	if len(have) != len(want) {
		t.Errorf("manifests %d, want %d", len(have), len(want))
	}
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "private") {
		t.Errorf("withheld text left: %s", raw)
	}
}
