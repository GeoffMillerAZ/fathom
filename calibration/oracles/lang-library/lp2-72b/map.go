// The change table of README.md. Tier: provisional.
package main

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"google.golang.org/protobuf/types/descriptorpb"
)

// change is one native surface change and the delta keys that state it.
type change struct {
	Category string
	Entity   string
	Keys     []string
	Change   string
	Prefix   bool // only the new package prefix
}

// surface is one side of a file: type kinds, operations, and fields.
type surface struct {
	pkg    string
	types  map[string]string
	ops    map[string]bool
	fields map[[2]string]field
}

type field struct {
	kind     string
	required bool
}

func protoSurface(fd *descriptorpb.FileDescriptorProto) surface {
	root := fd.GetPackage()
	// Keys are full names. diff pairs by them and reports the name without the package.
	s := surface{root, map[string]string{}, map[string]bool{}, map[[2]string]field{}}
	join := func(a, b string) string { return strings.TrimPrefix(a+"."+b, ".") }
	legacy := func(f *descriptorpb.FeatureSet, inherited bool) bool {
		if f == nil || f.FieldPresence == nil {
			return inherited
		}
		return f.GetFieldPresence() == descriptorpb.FeatureSet_LEGACY_REQUIRED
	}
	var message func(scope string, m *descriptorpb.DescriptorProto, inherited bool)
	message = func(scope string, m *descriptorpb.DescriptorProto, inherited bool) {
		if m.GetOptions().GetMapEntry() {
			return
		}
		name := join(scope, m.GetName())
		s.types[name] = "message"
		inherited = legacy(m.GetOptions().GetFeatures(), inherited)
		entries := map[string]string{}
		for _, n := range m.NestedType {
			if n.GetOptions().GetMapEntry() {
				kv := []string{}
				for _, f := range n.Field {
					kv = append(kv, f.GetType().String()+f.GetTypeName())
				}
				entries["."+name+"."+n.GetName()] = "map<" + strings.Join(kv, ",") + ">"
			}
		}
		for _, f := range m.Field {
			kind := f.GetType().String() + f.GetTypeName()
			if f.GetLabel() == descriptorpb.FieldDescriptorProto_LABEL_REPEATED {
				kind = "repeated " + kind
			}
			if entry := entries[f.GetTypeName()]; entry != "" {
				kind = entry
			}
			s.fields[[2]string{name, f.GetName()}] = field{kind,
				f.GetLabel() == descriptorpb.FieldDescriptorProto_LABEL_REQUIRED || legacy(f.GetOptions().GetFeatures(), inherited)}
		}
		for _, n := range m.NestedType {
			message(name, n, inherited)
		}
		for _, e := range m.EnumType {
			s.types[join(name, e.GetName())] = "enum"
		}
	}
	for _, m := range fd.MessageType {
		message(root, m, legacy(fd.GetOptions().GetFeatures(), false))
	}
	for _, e := range fd.EnumType {
		s.types[join(root, e.GetName())] = "enum"
	}
	for _, svc := range fd.Service {
		name := join(root, svc.GetName())
		s.types[name] = "service"
		for _, m := range svc.Method {
			s.ops[name+"."+m.GetName()] = true
		}
	}
	return s
}

var fullName = regexp.MustCompile(`\.[A-Za-z0-9_.]+`)

// repackaged is the old side with the names it declares under the new package.
func repackaged(s surface, pkg string) surface {
	rename := func(name string) string {
		if _, ok := s.types[name]; !ok {
			return name
		}
		return strings.TrimPrefix(pkg+"."+strings.TrimPrefix(name, s.pkg+"."), ".")
	}
	out := surface{pkg, map[string]string{}, map[string]bool{}, map[[2]string]field{}}
	for name, kind := range s.types {
		out.types[rename(name)] = kind
	}
	for name := range s.ops {
		at := strings.LastIndex(name, ".")
		out.ops[rename(name[:at])+name[at:]] = true
	}
	for at, f := range s.fields {
		f.kind = fullName.ReplaceAllStringFunc(f.kind, func(ref string) string { return "." + rename(ref[1:]) })
		out.fields[[2]string{rename(at[0]), at[1]}] = f
	}
	return out
}

// protoChanges is diff with the package rule. When the package differs, the
// changes that vanish once the old names carry the new prefix are marked.
func protoChanges(a, b *descriptorpb.FileDescriptorProto) []change {
	old, next := protoSurface(a), protoSurface(b)
	out := diff(old, next)
	if old.pkg == next.pkg {
		return out
	}
	id := func(c change) string { return c.Entity + " " + c.Keys[0] + " " + c.Change }
	moved, plain := map[string]change{}, map[string]bool{}
	for _, c := range diff(repackaged(old, next.pkg), next) {
		moved[id(c)] = c
	}
	for i, c := range out {
		plain[id(c)] = true
		_, stays := moved[id(c)]
		out[i].Prefix = !stays
	}
	for _, key := range slices.Sorted(maps.Keys(moved)) {
		if !plain[key] {
			out = append(out, moved[key])
		}
	}
	return append(out, change{Category: "package", Keys: []string{"idl.package"}, Change: "changed"})
}

func diff(old, next surface) []change {
	out := []change{}
	oldPkg, newPkg := old.pkg, next.pkg
	rel := func(name, pkg string) string { return strings.TrimPrefix(name, pkg+".") }
	for name, kind := range old.types {
		is, ok := next.types[name]
		switch {
		case !ok:
			out = append(out, change{"type", rel(name, oldPkg), []string{"idl.type"}, "removed", false})
		case is != kind:
			out = append(out, change{"type", rel(name, newPkg), []string{"idl.type"}, "changed", false})
		}
	}
	for name := range next.types {
		if _, ok := old.types[name]; !ok {
			out = append(out, change{"type", rel(name, newPkg), []string{"idl.type"}, "added", false})
		}
	}
	for name := range old.ops {
		if !next.ops[name] {
			out = append(out, change{"operation", rel(name, oldPkg), []string{"idl.operation"}, "removed", false})
		}
	}
	for name := range next.ops {
		if !old.ops[name] {
			out = append(out, change{"operation", rel(name, newPkg), []string{"idl.operation"}, "added", false})
		}
	}
	both := func(n string) []string { return []string{"idl.field." + n, "idl.fieldtype." + n} }
	for at, was := range old.fields {
		is, ok := next.fields[at]
		if !ok {
			out = append(out, change{"field", rel(at[0], oldPkg), both(at[1]), "removed", false})
			continue
		}
		if is.kind != was.kind {
			out = append(out, change{"field", rel(at[0], newPkg), []string{"idl.fieldtype." + at[1]}, "changed", false})
		}
		if is.required != was.required {
			out = append(out, change{"required-ness", rel(at[0], newPkg), []string{"idl.field." + at[1]}, "changed", false})
		}
	}
	for at := range next.fields {
		if _, ok := old.fields[at]; !ok {
			out = append(out, change{"field", rel(at[0], newPkg), both(at[1]), "added", false})
		}
	}
	return out
}

func at(v any, path ...string) any {
	for _, key := range path {
		m, _ := v.(map[string]any)
		v = m[key]
	}
	return v
}

func names(v any) []string {
	out := []string{}
	switch x := v.(type) {
	case []any:
		for _, n := range x {
			if s, ok := n.(string); ok {
				out = append(out, s)
			}
		}
	case map[string]any:
		for n := range x {
			out = append(out, n)
		}
		slices.Sort(out)
	}
	return out
}

var (
	methods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}
	formats = []string{"binary", "byte", "date", "date-time", "double", "float", "int32", "int64"}
)

// typeDiffers says whether oasdiff's diff of one property changes its declared type.
func typeDiffers(d any) bool {
	for _, key := range []string{"type", "allOf", "anyOf", "oneOf"} {
		if at(d, key) != nil {
			return true
		}
	}
	for _, key := range []string{"format", "title"} {
		for _, end := range []string{"from", "to"} {
			s, _ := at(d, key, end).(string)
			if key == "format" && slices.Contains(formats, s) || key == "title" && strings.HasPrefix(s, "#") {
				return true
			}
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		if child := at(d, key); child != nil && (at(child, "schemaAdded") == true || at(child, "schemaDeleted") == true || typeDiffers(child)) {
			return true
		}
	}
	return false
}

// openAPIChanges maps oasdiff's full diff. old and next are the specs it read.
func openAPIChanges(full, old, next map[string]any) []change {
	out := []change{}
	add := func(category, entity, how string, keys ...string) {
		out = append(out, change{category, entity, keys, how, false})
	}
	schemas := at(full, "components", "schemas")
	for _, side := range []struct {
		word, how string
		spec      map[string]any
	}{{"added", "added", next}, {"deleted", "removed", old}} {
		for _, s := range names(at(schemas, side.word)) {
			add("type", s, side.how, "idl.type")
			for _, p := range names(at(side.spec, "components", "schemas", s, "properties")) {
				add("field", s, side.how, "idl.field."+p, "idl.fieldtype."+p)
			}
		}
		for _, section := range []string{"paths", "webhooks"} {
			for _, route := range names(at(full, section, side.word)) {
				for _, m := range names(at(side.spec, section, route)) {
					if slices.Contains(methods, m) {
						add("operation", strings.ToUpper(m)+" "+route, side.how, "idl.operation")
					}
				}
			}
		}
	}
	for _, section := range []string{"paths", "webhooks"} {
		for _, route := range names(at(full, section, "modified")) {
			ops := at(full, section, "modified", route, "operations")
			for _, m := range names(at(ops, "added")) {
				add("operation", strings.ToUpper(m)+" "+route, "added", "idl.operation")
			}
			for _, m := range names(at(ops, "deleted")) {
				add("operation", strings.ToUpper(m)+" "+route, "removed", "idl.operation")
			}
		}
	}
	for _, s := range names(at(schemas, "modified")) {
		d := at(schemas, "modified", s)
		for _, p := range names(at(d, "properties", "added")) {
			add("field", s, "added", "idl.field."+p, "idl.fieldtype."+p)
		}
		for _, p := range names(at(d, "properties", "deleted")) {
			add("field", s, "removed", "idl.field."+p, "idl.fieldtype."+p)
		}
		for _, p := range names(at(d, "properties", "modified")) {
			if typeDiffers(at(d, "properties", "modified", p)) {
				add("field", s, "changed", "idl.fieldtype."+p)
			}
		}
		for _, p := range append(names(at(d, "required", "added")), names(at(d, "required", "deleted"))...) {
			was := slices.Contains(names(at(old, "components", "schemas", s, "properties")), p)
			is := slices.Contains(names(at(next, "components", "schemas", s, "properties")), p)
			if was && is {
				add("required-ness", s, "changed", "idl.field."+p)
			}
		}
	}
	return out
}

// row is one change or unknown row of the delta.
type row struct {
	Entity   string `json:"entity"`
	Template string `json:"template"`
	Key      string `json:"key"`
	Change   string `json:"change"`
	Reason   string `json:"reason"`
}

type verdict struct {
	Native                 map[string]int // by category
	Found, Unknown, Missed int
	Rows                   int      // every change row
	Wrong, Absent          []string // "entity key change"
	Reasons                map[string]int
}

func compare(native []change, changes, unknown []row, stem string) verdict {
	v := verdict{Native: map[string]int{}, Rows: len(changes), Reasons: map[string]int{}}
	rel := func(e string) string { return strings.TrimPrefix(e, stem+".") }
	for _, u := range unknown {
		v.Reasons[cmp.Or(u.Template, "*")+" "+u.Reason]++
	}
	ours, theirs := map[string]bool{}, map[string]bool{}
	for _, n := range native {
		for _, k := range n.Keys {
			theirs[n.Entity+" "+k+" "+n.Change] = true
		}
	}
	for _, c := range changes {
		if c.Key == "idl.unread" || !strings.HasPrefix(c.Key, "idl.") {
			continue
		}
		at := rel(c.Entity) + " " + c.Key + " " + c.Change
		ours[at] = true
		if !theirs[at] {
			v.Wrong = append(v.Wrong, at)
		}
	}
	covered := func(entity, key string) bool {
		return slices.ContainsFunc(unknown, func(u row) bool {
			prefix, wild := strings.CutSuffix(u.Template, "*")
			return (u.Entity == "" || rel(u.Entity) == entity) &&
				(u.Template == "" || u.Template == key || wild && strings.HasPrefix(key, prefix))
		})
	}
	repackage := ours[" idl.package changed"]
	for _, n := range native {
		if n.Category == "package" {
			// The row of the delta is no native change of its own.
			if !repackage {
				v.Missed++
				v.Absent = append(v.Absent, " idl.package changed")
			}
			continue
		}
		v.Native[n.Category]++
		if n.Prefix && repackage {
			v.Found++
			continue
		}
		unread, missed := false, false
		for _, k := range n.Keys {
			switch {
			case ours[n.Entity+" "+k+" "+n.Change]:
			case covered(n.Entity, k):
				unread = true
			default:
				missed = true
				v.Absent = append(v.Absent, n.Entity+" "+k+" "+n.Change)
			}
		}
		switch {
		case missed:
			v.Missed++
		case unread:
			v.Unknown++
		default:
			v.Found++
		}
	}
	slices.Sort(v.Wrong)
	slices.Sort(v.Absent)
	return v
}
