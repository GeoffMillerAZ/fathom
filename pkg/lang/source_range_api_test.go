package lang_test

import (
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestSourceRangePublicAliasContract(t *testing.T) {
	indexType := reflect.TypeFor[lang.SourceIndex]()
	rangeType := reflect.TypeFor[lang.SourceRange]()
	wanted := []struct {
		name string
		tag  string
		typ  reflect.Type
	}{
		{"StartByte", "start_byte", reflect.TypeFor[int]()},
		{"EndByte", "end_byte", reflect.TypeFor[int]()},
		{"Line", "line", reflect.TypeFor[uint64]()},
		{"Col", "col", reflect.TypeFor[uint64]()},
		{"EndLine", "end_line", reflect.TypeFor[uint64]()},
		{"EndCol", "end_col", reflect.TypeFor[uint64]()},
	}
	if rangeType.NumField() != len(wanted) {
		t.Fatalf("SourceRange has %d fields, want %d", rangeType.NumField(), len(wanted))
	}
	for i, want := range wanted {
		got := rangeType.Field(i)
		if got.Name != want.name || got.Type != want.typ || got.Tag.Get("json") != want.tag || !got.IsExported() {
			t.Errorf("SourceRange field %d = %s %v %q, want %s %v %q", i, got.Name, got.Type, got.Tag, want.name, want.typ, want.tag)
		}
	}
	method, ok := indexType.MethodByName("Range")
	want := reflect.TypeFor[func(lang.SourceIndex, int, int) (lang.SourceRange, bool)]()
	if !ok || method.Type != want {
		t.Fatalf("SourceIndex.Range = %v, want %v", method.Type, want)
	}
}
