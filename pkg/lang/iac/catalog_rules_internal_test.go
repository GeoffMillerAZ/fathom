package iac

import (
	"reflect"
	"strings"
	"testing"
)

func TestCatalogFieldRulesAreKeyedByContractFields(t *testing.T) {
	ruled := map[string]bool{}
	for _, r := range catalogFieldRules {
		ruled[r.field] = true
	}
	typ := reflect.TypeOf(ContractAttr{})
	for i := range typ.NumField() {
		field, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if field == "" {
			field = typ.Field(i).Name
		}
		if !ruled[field] {
			t.Errorf("%s: a contract field with no rule", field)
		}
		delete(ruled, field)
	}
	if len(ruled) > 0 {
		t.Errorf("rules for no field: %v", ruled)
	}
}
