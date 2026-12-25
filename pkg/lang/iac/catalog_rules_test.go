package iac_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

// TestCatalogDiffCoversEveryField seeds one catalog pair per field of a contract attribute. It walks ContractAttr, so
// a new field with no seeded pair fails.
func TestCatalogDiffCoversEveryField(t *testing.T) {
	type obj = map[string]any
	attr := func(a obj) obj { return obj{"attributes": obj{"x": a}} }
	block := func(b obj) obj {
		b["block"] = obj{"attributes": obj{"a": obj{"type": "string", "optional": true}}}
		return obj{"block_types": obj{"x": b}}
	}
	str := func(extra ...string) obj {
		a := obj{"type": "string", "optional": true}
		for _, k := range extra {
			a[k] = true
		}
		return attr(a)
	}
	nested := func(mode string) obj {
		return attr(obj{"optional": true, "nested_type": obj{"nesting_mode": mode, "attributes": obj{}}})
	}
	type seed struct {
		from, to obj
		path     string
		want     string
	}
	seeds := map[string][]seed{
		"path":  {{str(), obj{"attributes": obj{"y": obj{"type": "string", "optional": true}}}, "x", "removed"}},
		"block": {{str(), block(obj{"nesting_mode": "list"}), "x[*]", "added"}},
		"type":  {{str(), attr(obj{"type": "number", "optional": true}), "x", "type_changed"}},
		"required": {
			{str(), attr(obj{"type": "string", "required": true}), "x", "newly_required"},
			{attr(obj{"type": "string", "required": true}), str(), "x", "settability_changed"},
		},
		"optional":   {{str("computed"), attr(obj{"type": "string", "computed": true}), "x", "settability_changed"}},
		"computed":   {{str(), str("computed"), "x", "settability_changed"}},
		"sensitive":  {{str(), str("sensitive"), "x", "sensitivity_changed"}},
		"write_only": {{str(), str("write_only"), "x", "write_only_changed"}},
		"deprecated": {
			{str(), str("deprecated"), "x", "newly_deprecated"},
			{str("deprecated"), str(), "x", "no_longer_deprecated"},
		},
		"min_items": {{block(obj{"nesting_mode": "list", "min_items": 1}), block(obj{"nesting_mode": "list", "min_items": 2}), "x[*]", "min_items_changed"}},
		"max_items": {{block(obj{"nesting_mode": "list", "max_items": 1}), block(obj{"nesting_mode": "list"}), "x[*]", "max_items_changed"}},
		"nesting":   {{block(obj{"nesting_mode": "list"}), block(obj{"nesting_mode": "set"}), "x[*]", "nesting_changed"}, {nested("list"), nested("set"), "x", "nesting_changed"}},
		// A Terraform export states no replacement fact, so a shared attribute is always unknown here.
		"replacement": {{str(), str(), "x", "replacement_unknown"}},
		// json_path is where the entry was read, not part of the contract.
		"json_path": {},
		// An export states no update type, and replacement carries what it decides.
		"update_type": {},
	}
	export := func(block obj) string {
		b, err := json.Marshal(obj{"format_version": "1.0", "provider_schemas": obj{"registry.terraform.io/example/fx": obj{
			"resource_schemas": obj{"fx_w": obj{"version": 0, "block": block}}, "data_source_schemas": obj{},
		}}})
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "s.json")
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	typ := reflect.TypeOf(iac.ContractAttr{})
	for i := range typ.NumField() {
		field, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if field == "" {
			field = typ.Field(i).Name
		}
		list, ok := seeds[field]
		if !ok {
			t.Errorf("%s: a contract field with no seeded pair and no rule", field)
		}
		for _, s := range list {
			d, err := iac.DiffCatalog(importExports(t, "1.0.0", export(s.from)), "1.0.0", importExports(t, "1.1.0", export(s.to)), "1.1.0")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(d.Attributes, func(r iac.CatalogAttributeChange) bool {
				return r.Path == s.path && slices.Contains(r.Changes, s.want)
			}) {
				t.Errorf("%s: want %s on %s, got %+v", field, s.want, s.path, d.Attributes)
			}
		}
	}
}
