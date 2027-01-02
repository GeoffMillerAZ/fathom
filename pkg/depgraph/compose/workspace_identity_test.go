package compose

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
	"testing"
)

// npm 11.19.1 pkg get name --workspaces and pnpm 12.30.1 -r list
// --depth=-1 supplied these letters in the directory order below.
// Each potential member declares a different package. Check both the
// individually matched imports and the units exposed by rollup.
func TestWorkspaceMembershipAcrossRoots(t *testing.T) {
	dirs := []string{"packages/unit", "packages/a/unit", "packages/private/unit", "packages/.hidden/unit", "packages/private/other", "elsewhere/unit", "packages", "packages/b/nested/unit"}
	consumer := map[string]string{}
	deps := map[string]string{}
	for i := range dirs {
		name := "pkg-" + string(rune('a'+i))
		consumer["index.ts"] += "import \"" + name + "\";\n"
		deps[name] = "1.0.0"
	}
	depJSON, _ := json.Marshal(deps)
	consumer["package.json"] = `{"name":"app","dependencies":` + string(depJSON) + "}"
	app := stitchRoot(t, "app", consumer)
	for _, tc := range []struct {
		label     string
		patterns  []string
		npm, pnpm string
	}{
		{"middle", []string{"packages/**/unit"}, "abch", "abch"},
		{"exclude first", []string{"!packages/private/**", "packages/**/unit"}, "abh", "abh"},
		{"exclude last", []string{"packages/**/unit", "!packages/private/**"}, "abh", "abh"},
		{"trailing", []string{"packages/**"}, "abcegh", "abcegh"},
		{"reinclusion", []string{"packages/**/unit", "!packages/**/a/**", "packages/a/unit"}, "abch", "ach"},
	} {
		for _, pnpm := range []bool{false, true} {
			label, want := "npm", tc.npm
			if pnpm {
				label, want = "pnpm", tc.pnpm
			}
			t.Run(label+"/"+tc.label, func(t *testing.T) {
				patterns, _ := json.Marshal(tc.patterns)
				files := map[string]string{"package.json": `{"name":"root","workspaces":{"packages":` + string(patterns) + `}}`}
				if pnpm {
					files["package.json"] = `{"name":"root","workspaces":["elsewhere/*"]}`
					files["pnpm-workspace.yaml"] = "packages: " + string(patterns)
				}
				var units []string
				for i, d := range dirs {
					suffix := rune('a' + i)
					name := "pkg-" + string(suffix)
					files[path.Join(d, "package.json")] = `{"name":"` + name + `","version":"1.0.0"}`
					if strings.ContainsRune(want, suffix) {
						units = append(units, "npm-package:"+name)
					}
				}
				matches := MatchRootPackages([]Root{app, stitchRoot(t, "ws", files)})
				if len(matches) != len(dirs) {
					t.Fatalf("got %d records for %d declared imports", len(matches), len(dirs))
				}
				seen := map[int]bool{}
				for _, m := range matches {
					if seen[m.Line] {
						t.Fatalf("duplicate record for import line %d", m.Line)
					}
					seen[m.Line] = true
					i := m.Line - 1
					if i < 0 || i >= len(dirs) {
						t.Fatalf("unexpected import line %d", m.Line)
					}
					suffix := rune('a' + i)
					if strings.ContainsRune(want, suffix) {
						if m.Target != "ws" || m.Dir != dirs[i] || m.Package != "pkg-"+string(suffix) || m.Reason != "" {
							t.Errorf("member %s: %+v", dirs[i], m)
						}
					} else if m.Target != "" || m.Reason != "identity-not-member" {
						t.Errorf("outsider %s: %+v", dirs[i], m)
					}
				}
				doc := runRollupTest(t, writeRollupTree(t, files))
				if got := rollupIDs(doc); !slices.Equal(got, units) {
					t.Errorf("rollup %v, want %v", got, units)
				}
			})
		}
	}
}

func TestWorkspaceIdentityRefusesUnknownMembership(t *testing.T) {
	app := stitchConsumers(t, "app")[1]
	for _, tc := range []struct{ name, root, pnpm string }{
		{"bad pnpm", `{"workspaces":["packages/*"]}`, "packages: ["},
		{"bad package", `{"workspaces":"packages/*"}`, ""},
		{"unknown exclusion", `{"workspaces":["packages/*","!packages/{u,b}"]}`, ""},
		{"bad top", `{`, ""},
		{"invalid dependency type", `{"dependencies":{"bad":7},"workspaces":["elsewhere/*"]}`, ""},
		{"invalid glob", `{"workspaces":["packages/*","!packages/[a"]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"package.json": tc.root, "packages/u/package.json": `{"name":"@acme/util"}`}
			if tc.pnpm != "" {
				files["pnpm-workspace.yaml"] = tc.pnpm
			}
			ws := stitchRoot(t, "ws", files)
			got := MatchRootPackages([]Root{app, ws})
			if len(got) != 1 || got[0].Target != "" || got[0].Reason != "identity-unread" {
				t.Errorf("unknown membership: %+v", got)
			}
			if arcs := crossArcs(t, app, ws); len(arcs) != 0 {
				t.Errorf("invented arc %v", arcs)
			}
		})
	}
}

func TestUnreadManifestPrecedesUnmeasuredCargo(t *testing.T) {
	cargo := stitchConsumers(t, "app")[2]
	for _, tc := range []struct{ body, want string }{
		{"[package", "identity-unread"},
		{"[package]\nname = \"shared_core\"\n", "ecosystem-unmeasured"},
	} {
		found := stitchRoot(t, "core", map[string]string{"Cargo.toml": tc.body})
		got := MatchRootPackages([]Root{cargo, found})
		if len(got) != 1 || got[0].Target != "" || got[0].Reason != tc.want {
			t.Errorf("want %s, got %+v", tc.want, got)
		}
	}
}

func TestWorkspaceGlobBacktracking(t *testing.T) {
	for _, tc := range []struct {
		pattern, dir string
		want         bool
	}{
		{"**/a/**/b", "x/a/a/u/b", true},
		{"**/a/**/b", "x/a/.hidden/b", false},
		{"**/.hidden/**", "x/a/.hidden/b", true},
		{"**/a/b", "x/a/a/b", true},
		{"**/a/**", "a", true},
		{strings.Repeat("**/", 64) + "unit", strings.Repeat("x/", 64) + "other", false},
	} {
		if got := rollupGlob(strings.Split(tc.pattern, "/"), strings.Split(tc.dir, "/")); got != tc.want {
			t.Errorf("%q in %q: got %v", tc.dir, tc.pattern, got)
		}
	}
}
