package iac_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"golang.org/x/mod/semver"
)

const diffExportA = `{"format_version":"1.0","provider_schemas":{"registry.opentofu.org/example/widget":{
 "provider":{"version":0,"block":{"attributes":{}}},
 "resource_schemas":{
  "widget_gone":{"version":1,"block":{"attributes":{"id":{"type":"string","computed":true}}}},
  "widget_thing":{"version":1,"block":{"attributes":{
    "dropped":{"type":"string","optional":true},
    "missing_after":{"type":"string","optional":true},
    "missing_before":{"type":"string"},
    "must":{"type":"string","optional":true},
    "old":{"type":"string","optional":true},
    "secret":{"type":"string","optional":true},
    "same":{"type":"string","optional":true},
    "nest":{"nested_type":{"nesting_mode":"list","attributes":{"k":{"type":"string","optional":true}}},"optional":true}},
   "block_types":{"rule":{"nesting_mode":"list","block":{"attributes":{"a":{"type":"string","optional":true}}}}}}}},
 "data_source_schemas":{}}}}`

const diffExportB = `{"format_version":"1.0","provider_schemas":{"registry.opentofu.org/example/widget":{
 "provider":{"version":0,"block":{"attributes":{}}},
 "resource_schemas":{
  "widget_new":{"version":1,"block":{"attributes":{"id":{"type":"string","computed":true}}}},
  "widget_thing":{"version":1,"block":{"attributes":{
    "undeclared":{"type":"string"},
    "missing_after":{"type":"string"},
    "missing_before":{"type":"string","required":true},
    "fresh":{"type":"string","required":true},
    "must":{"type":"string","required":true},
    "old":{"type":"string","optional":true,"deprecated":true},
    "secret":{"type":"string","optional":true,"sensitive":true},
    "same":{"type":"string","optional":true},
    "nest":{"nested_type":{"nesting_mode":"list","attributes":{"k":{"type":"string","optional":true,"sensitive":true}}},"optional":true}},
   "block_types":{"rule":{"nesting_mode":"list","min_items":1,"block":{"deprecated":true,"attributes":{"a":{"type":"string","optional":true}}}}}}}},
 "data_source_schemas":{}}}}`

// diffPair is two provider schema exports and the versions they were made at.
type diffPair struct{ name, va, fileA, vb, fileB string }

// TestDiffCatalogAgreesWithSchemaDiff holds DiffCatalog to a diff of the two exports themselves, which shares no
// code with the catalog. The hand-written pair always runs. FATHOM_CATALOG_DIFF_CORPUS names a folder of pinned
// pairs, one folder each holding <version>.json twice (docs/bench/readings/library-platform/lp2-35-catalog-diff.md).
func TestDiffCatalogAgreesWithSchemaDiff(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "a.json"), filepath.Join(d, "b.json")
	for p, s := range map[string]string{a: diffExportA, b: diffExportB} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("fixture", func(t *testing.T) {
		diff := agreeWithExports(t, diffPair{"fixture", "1.0.0", a, "1.1.0", b})
		got := map[string]string{}
		for _, r := range diff.Attributes {
			got[r.Path] = strings.Join(r.Changes, ",")
		}
		want := map[string]string{
			"dropped":        "removed",
			"fresh":          "added,newly_required",
			"undeclared":     "added,required_unknown",
			"missing_before": "required_unknown,replacement_unknown",
			"missing_after":  "required_unknown,replacement_unknown",
			"must":           "newly_required,replacement_unknown",
			"nest":           "replacement_unknown",
			"nest[*].k":      "sensitivity_changed,replacement_unknown",
			"old":            "newly_deprecated,replacement_unknown",
			"rule[*]":        "newly_required,newly_deprecated,replacement_unknown",
			"rule[*].a":      "replacement_unknown",
			"same":           "replacement_unknown",
			"secret":         "sensitivity_changed,replacement_unknown",
		}
		for p, w := range want {
			if got[p] != w {
				t.Errorf("%s: %q, want %q", p, got[p], w)
			}
		}
		if len(got) != len(want) {
			t.Errorf("rows %v", got)
		}
		if len(diff.TypesAdded) != 1 || diff.TypesAdded[0].Type != "widget_new" || len(diff.TypesRemoved) != 1 || diff.TypesRemoved[0].Type != "widget_gone" {
			t.Errorf("types added %v removed %v", diff.TypesAdded, diff.TypesRemoved)
		}
	})
	t.Run("corpus", func(t *testing.T) {
		root := os.Getenv("FATHOM_CATALOG_DIFF_CORPUS")
		if root == "" {
			t.Skip("FATHOM_CATALOG_DIFF_CORPUS is not set")
		}
		dirs, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range dirs {
			files, _ := filepath.Glob(filepath.Join(root, e.Name(), "*.json"))
			if len(files) != 2 {
				continue
			}
			agreeWithExports(t, catalogPair(t, e.Name(), files))
			n++
		}
		if n == 0 {
			t.Fatal("the corpus folder holds no pair")
		}
	})
}

func catalogPair(t *testing.T, name string, files []string) diffPair {
	t.Helper()
	ver := func(p string) string { return strings.TrimSuffix(filepath.Base(p), ".json") }
	a, b := files[0], files[1]
	va, vb := "v"+ver(a), "v"+ver(b)
	if !semver.IsValid(va) || !semver.IsValid(vb) || semver.Compare(va, vb) == 0 {
		t.Fatalf("%s: expected two distinct provider versions, got %s and %s", name, a, b)
	}
	if semver.Compare(va, vb) > 0 {
		a, b = b, a
	}
	return diffPair{name, ver(a), a, ver(b), b}
}

func TestCatalogPairVersionOrder(t *testing.T) {
	for _, files := range [][]string{{"9.9.0.json", "10.0.0.json"}, {"10.0.0.json", "9.9.0.json"}} {
		if got := catalogPair(t, "fixture", files); got != (diffPair{"fixture", "9.9.0", "9.9.0.json", "10.0.0", "10.0.0.json"}) {
			t.Errorf("wrong direction: %+v", got)
		}
	}
}

func TestDiffCatalogUnreadType(t *testing.T) {
	// The export is valid JSON but one flag has the wrong type.
	bad := strings.Replace(diffExportA, `"dropped":{"type":"string","optional":true}`, `"dropped":{"type":"string","optional":"yes"}`, 1)
	load := func(body string) *iac.Catalog {
		t.Helper()
		file := filepath.Join(t.TempDir(), "schema.json")
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return importExports(t, "1.0.0", file)
	}
	broken, good := load(bad), load(diffExportB)
	for _, tc := range []struct {
		side string
		a, b *iac.Catalog
	}{{"from", broken, good}, {"to", good, broken}} {
		diff, err := iac.DiffCatalog(tc.a, "1.0.0", tc.b, "1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		want := iac.UnreadType{Kind: iac.KindResource, Type: "widget_thing", Side: tc.side, Code: "corrupt"}
		if !slices.Equal(diff.Unread, []iac.UnreadType{want}) || len(diff.Attributes) != 0 {
			t.Errorf("%s: unread %+v, attribute rows %d", tc.side, diff.Unread, len(diff.Attributes))
		}
	}
}

func importExports(t *testing.T, v, file string) *iac.Catalog {
	t.Helper()
	res, err := iac.ImportCatalog(iac.ImportRequest{Dir: t.TempDir(), Exports: []iac.Export{{Version: v, Path: file}}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := iac.OpenCatalog(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func agreeWithExports(t *testing.T, p diffPair) *iac.CatalogDiff {
	t.Helper()
	diff, err := iac.DiffCatalog(importExports(t, p.va, p.fileA), p.va, importExports(t, p.vb, p.fileB), p.vb)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range diff.Attributes {
		if r.ReplacementFrom == "in_place" || r.ReplacementTo == "in_place" {
			t.Errorf("%s: %s %s reads in place", p.name, r.Type, r.Path)
		}
		for _, c := range r.Changes {
			if c != iac.ChangeReplacementUnknown {
				got = append(got, string(r.Kind)+" "+r.Type+" "+r.Path+" "+c)
			}
		}
		// An export states no replacement fact, so every attribute on both sides reads unknown.
		if !slices.Contains(r.Changes, iac.ChangeAdded) && !slices.Contains(r.Changes, iac.ChangeRemoved) &&
			(!slices.Contains(r.Changes, iac.ChangeReplacementUnknown) || r.ReplacementFrom != "unknown" || r.ReplacementTo != "unknown") {
			t.Errorf("%s: %s %s: replacement %v %q %q", p.name, r.Type, r.Path, r.Changes, r.ReplacementFrom, r.ReplacementTo)
		}
	}
	for _, x := range diff.TypesAdded {
		got = append(got, string(x.Kind)+" "+x.Type+" type_added")
	}
	for _, x := range diff.TypesRemoved {
		got = append(got, string(x.Kind)+" "+x.Type+" type_removed")
	}
	if len(diff.Unread) != 0 {
		t.Errorf("%s: unread %v", p.name, diff.Unread)
	}
	want := exportDiff(t, p.fileA, p.fileB)
	sort.Strings(got)
	agree := 0
	for _, w := range want {
		if _, ok := slices.BinarySearch(got, w); ok {
			agree++
		}
	}
	t.Logf("%s: %s -> %s: schema diff %d, catalog diff %d, agreeing %d", p.name, p.va, p.vb, len(want), len(got), agree)
	if !slices.Equal(got, want) {
		t.Errorf("%s: catalog diff and schema diff differ\ncatalog %v\nschema  %v", p.name, got, want)
	}
	return diff
}

type flags struct {
	required, deprecated, sensitive, optional, computed, writeOnly bool
	typ, nesting                                                   string
	min, max                                                       float64
}

// exportDiff reads the two exports with plain maps and lists what changed between them.
func exportDiff(t *testing.T, fileA, fileB string) []string {
	t.Helper()
	load := func(file string) map[string]map[string]flags {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Providers map[string]map[string]any `json:"provider_schemas"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		types := map[string]map[string]flags{}
		obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
		set := func(m map[string]any, k string) bool { v, _ := m[k].(bool); return v }
		var attrs func(out map[string]flags, prefix string, as map[string]any)
		attrs = func(out map[string]flags, prefix string, as map[string]any) {
			for name, v := range as {
				a := obj(v)
				f := flags{required: set(a, "required"), deprecated: set(a, "deprecated"), sensitive: set(a, "sensitive"),
					optional: set(a, "optional"), computed: set(a, "computed"), writeOnly: set(a, "write_only")}
				if ty, err := json.Marshal(a["type"]); err == nil {
					f.typ = string(ty)
				}
				if n := obj(a["nested_type"]); n != nil {
					f.typ = "nested_type"
					f.nesting, _ = n["nesting_mode"].(string)
				}
				out[prefix+name] = f
				if n := obj(a["nested_type"]); n != nil {
					sep := "."
					if n["nesting_mode"] == "list" || n["nesting_mode"] == "set" {
						sep = "[*]."
					}
					attrs(out, prefix+name+sep, obj(n["attributes"]))
				}
			}
		}
		var block func(out map[string]flags, prefix string, b map[string]any)
		block = func(out map[string]flags, prefix string, b map[string]any) {
			attrs(out, prefix, obj(b["attributes"]))
			for name, v := range obj(b["block_types"]) {
				bt := obj(v)
				minItems, _ := bt["min_items"].(float64)
				maxItems, _ := bt["max_items"].(float64)
				mode, _ := bt["nesting_mode"].(string)
				out[prefix+name+"[*]"] = flags{required: minItems > 0, deprecated: set(obj(bt["block"]), "deprecated"),
					nesting: mode, min: minItems, max: maxItems}
				block(out, prefix+name+"[*].", obj(bt["block"]))
			}
		}
		for _, p := range doc.Providers {
			for section, kind := range map[string]string{"resource_schemas": "resource", "data_source_schemas": "data_source", "ephemeral_resource_schemas": "ephemeral_resource"} {
				for typ, v := range obj(p[section]) {
					out := map[string]flags{}
					block(out, "", obj(obj(v)["block"]))
					types[kind+" "+typ] = out
				}
			}
		}
		return types
	}
	// An attribute with no setting flags gives no evidence either way.
	// Blocks instead state requiredness through their minimum item count.
	unstated := func(f flags) bool { return f.typ != "" && !f.optional && !f.computed && !f.required }
	a, b := load(fileA), load(fileB)
	out := []string{}
	for typ, before := range a {
		after, ok := b[typ]
		if !ok {
			out = append(out, typ+" type_removed")
			continue
		}
		for path, f := range before {
			g, ok := after[path]
			if !ok {
				out = append(out, typ+" "+path+" removed")
				continue
			}
			unknown := !f.required && (unstated(f) || unstated(g))
			if unknown {
				out = append(out, typ+" "+path+" required_unknown")
			} else if g.required && !f.required {
				out = append(out, typ+" "+path+" newly_required")
			}
			if g.deprecated && !f.deprecated {
				out = append(out, typ+" "+path+" newly_deprecated")
			}
			if g.sensitive != f.sensitive {
				out = append(out, typ+" "+path+" sensitivity_changed")
			}
			// A block states no type, and its requiredness is its minimum.
			block := strings.HasSuffix(path, "[*]") && g.typ == ""
			for word, differs := range map[string]bool{
				"no_longer_deprecated": f.deprecated && !g.deprecated,
				"type_changed":         g.typ != f.typ,
				"settability_changed": !block && !unknown && !(g.required && !f.required) &&
					(g.required != f.required || g.optional != f.optional || g.computed != f.computed),
				"write_only_changed": g.writeOnly != f.writeOnly,
				"nesting_changed":    g.nesting != f.nesting,
				"min_items_changed":  g.min != f.min && !(f.min == 0 && g.min == 1),
				"max_items_changed":  g.max != f.max,
			} {
				if differs {
					out = append(out, typ+" "+path+" "+word)
				}
			}
		}
		for path, g := range after {
			if _, ok := before[path]; ok {
				continue
			}
			out = append(out, typ+" "+path+" added")
			if g.required {
				out = append(out, typ+" "+path+" newly_required")
			} else if unstated(g) {
				out = append(out, typ+" "+path+" required_unknown")
			}
			if g.deprecated {
				out = append(out, typ+" "+path+" newly_deprecated")
			}
		}
	}
	for typ := range b {
		if _, ok := a[typ]; !ok {
			out = append(out, typ+" type_added")
		}
	}
	sort.Strings(out)
	return out
}
