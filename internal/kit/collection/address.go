// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/words"
)

// params are the names that an address of a list may use. Its filters are "f." and a field.
var params = []string{"view", "q", "group", "split", "sort", "from", "to", "dates", "all", "sel", "full", "scale", "since", "at", "ask", "pin",
	"reaches", "behind", "within", "title", "like", "when", "page", "size", "format"}

// Was gives the keys that the field had before, so that a saved link and kept evidence still work.
func (f Field[T]) Was(keys ...string) Field[T] {
	f.info.Was = append(slices.Clone(f.info.Was), keys...)
	return f
}

// Key is the key that a field has today. A key that no field had comes back as it is.
func (s Schema) Key(key string) string {
	for _, f := range s.Fields {
		if f.Key == key {
			return key
		}
	}
	for _, f := range s.Fields {
		if slices.Contains(f.Was, key) {
			return f.Key
		}
	}
	return key
}

// Current is an address with the names of today in place of the former ones of fields and values.
func (s Schema) Current(v url.Values) url.Values {
	if !slices.ContainsFunc(s.Fields, func(f FieldInfo) bool {
		return len(f.Was) > 0 || slices.ContainsFunc(f.Choices, func(c Choice) bool { return len(c.Was) > 0 })
	}) {
		return v
	}
	out := make(url.Values, len(v))
	for name, vals := range v {
		vals = slices.Clone(vals)
		short, ours := strings.CutPrefix(name, s.Prefix)
		filter, isFilter := strings.CutPrefix(short, "f.")
		switch {
		case !ours:
		case isFilter:
			key, rest, _ := strings.Cut(filter, ".") // a key has no dot
			f, _, ok := s.Field(s.Key(key))
			if !ok {
				break
			}
			for i, x := range vals {
				if at := slices.IndexFunc(f.Choices, func(c Choice) bool { return slices.Contains(c.Was, x) }); at >= 0 && !f.declares(x) {
					vals[i] = f.Choices[at].Value
				}
			}
			if name = s.Prefix + "f." + f.Key; rest != "" {
				name += "." + rest
			}
		case short == "group" || short == "split":
			for i := range vals {
				vals[i] = s.Key(vals[i])
			}
		case short == "sort":
			for i := range vals {
				parts := strings.Split(vals[i], ",")
				for j, part := range parts {
					key, down := strings.CutPrefix(part, "-")
					if parts[j] = s.Key(key); down {
						parts[j] = "-" + parts[j]
					}
				}
				vals[i] = strings.Join(parts, ",")
			}
		}
		out[name] = append(out[name], vals...)
	}
	return out
}

// Strays are the names in an address that this list does not know. A program that reads the list is
// refused with them, because an answer to another question looks right. A page has only those that are
// surely meant for the list, since something else on it may have names of its own.
func (s Schema) Strays(v url.Values, page bool) []Problem { return s.StraysFrom(params, v, page) }

// StraysFrom is Strays for something that shows the records in its own way and knows other names.
func (s Schema) StraysFrom(params []string, v url.Values, page bool) []Problem {
	var out []Problem
	for name := range v {
		short, ours := strings.CutPrefix(name, s.Prefix)
		if !ours || strings.HasPrefix(short, "f.") || slices.Contains(params, short) {
			continue
		}
		p := Problem{Param: name}
		if f, _, ok := s.Field(s.Key(short)); ok {
			p.Message = fmt.Sprintf("%q does nothing here. To filter by %s, write %q.", short, f.Label, "f."+f.Key)
			p.Allowed = []string{s.Prefix + "f." + f.Key}
		} else if at, near := words.Closest(short, params); near && len(short) > 3 {
			p.Message = fmt.Sprintf("%q does nothing here. Did you mean %q?", short, params[at])
			p.Allowed = []string{s.Prefix + params[at]}
		} else if !page {
			p.Message = fmt.Sprintf("%q does nothing here.", short)
			for _, name := range params {
				p.Allowed = append(p.Allowed, s.Prefix+name)
			}
		} else {
			continue
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Problem) int { return strings.Compare(a.Param, b.Param) })
	return out
}

// renamed reads a record that still has a former name of a value as one with the name of today. Otherwise
// a filter would count it under one name and look for it under the other.
func (f Field[T]) renamed() Field[T] {
	now := map[string]string{}
	for _, c := range f.info.Choices {
		for _, was := range c.Was {
			if !f.info.declares(was) {
				now[was] = c.Value
			}
		}
	}
	if len(now) == 0 {
		return f
	}
	if one := f.one; one != nil {
		f.one = func(r T) string {
			v := one(r)
			if to, ok := now[strings.TrimSpace(v)]; ok {
				return to
			}
			return v
		}
	}
	if many := f.many; many != nil {
		f.many = func(r T) []string {
			vs := slices.Clone(many(r)) // the record keeps its own
			for i, v := range vs {
				if to, ok := now[strings.TrimSpace(v)]; ok {
					vs[i] = to
				}
			}
			return vs
		}
	}
	return f
}

func (f FieldInfo) declares(value string) bool {
	return slices.ContainsFunc(f.Choices, func(c Choice) bool { return c.Value == value })
}

// Typed is the declared value that a person means who types its label, or either of them with other
// capitals. A field may hold values that were never declared, so another word comes back as it is. When
// no record has it, the answer says what there is.
func (f FieldInfo) Typed(value string) string {
	if value == "" || slices.ContainsFunc(f.Choices, func(c Choice) bool { return c.Value == value || slices.Contains(c.Was, value) }) {
		return value // the parser knows the former ones
	}
	for _, c := range f.Choices {
		if strings.EqualFold(c.Value, value) || strings.EqualFold(c.Label, value) {
			return c.Value
		}
	}
	return value
}

// Unheard are the values that a filter asks for, that their field does not declare and that no record
// has. A filter by one shows nothing, which looks like good news.
type Unheard[T any] struct {
	s     Schema
	left  []Filter // one value each
	found []keeper[T]
}

// Unheard prepares to find them. Show it every record with See. It is nil when every value is declared,
// and a nil one may be used.
func (c *Collection[T]) Unheard(filters ...Filter) *Unheard[T] {
	u := &Unheard[T]{s: c.schema}
	for _, f := range filters {
		field, _, ok := c.schema.Field(f.Key)
		if !ok || !field.Kind.Groupable() || len(field.Choices) == 0 {
			continue // the values of an open field are whatever the records have
		}
		for _, v := range f.Values {
			if v != "" && !field.declares(v) {
				u.left = append(u.left, Filter{Key: f.Key, Values: []string{v}})
			}
		}
	}
	if len(u.left) == 0 {
		return nil
	}
	u.found = c.keepers(c.schema.tests(u.left))
	return u
}

// See looks at a record.
func (u *Unheard[T]) See(it T) {
	if u == nil {
		return
	}
	for i := len(u.found) - 1; i >= 0; i-- {
		if u.found[i].pass(it) {
			u.found, u.left = slices.Delete(u.found, i, i+1), slices.Delete(u.left, i, i+1)
		}
	}
}

// Problems says which values no record had, and what there is.
func (u *Unheard[T]) Problems() []Problem {
	if u == nil {
		return nil
	}
	var out []Problem
	for _, f := range u.left {
		field, _, _ := u.s.Field(f.Key)
		p := Problem{Param: u.s.Prefix + "f." + f.Key, Message: fmt.Sprintf("None of these %s has %q as %s.", u.s.Many, f.Values[0], field.Label)}
		var names, both []string
		for _, c := range field.Choices {
			p.Allowed, names, both = append(p.Allowed, c.Value), append(names, c.label()), append(both, c.Value, c.label())
		}
		const most = 8
		if at, near := words.Closest(f.Values[0], both); near {
			p.Message += fmt.Sprintf(" Did you mean %q?", names[at/2])
		} else if more := len(names) - most; more > 0 {
			p.Message += fmt.Sprintf(" It can be %s and %d more.", strings.Join(names[:most], ", "), more)
		} else {
			p.Message += " It can be " + or(names) + "."
		}
		out = append(out, p)
	}
	return out
}

// and is a list in words: "Paid, Failed and Open". or is another one.
func and(names []string) string { return spoken(names, " and ") }
func or(names []string) string  { return spoken(names, " or ") }

func spoken(names []string, last string) string {
	n := len(names)
	if n < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:n-1], ", ") + last + names[n-1]
}

// Refusal is an address that a program must not get an answer to, because the answer would be to
// another question.
type Refusal struct{ Problems []Problem }

func (r *Refusal) Error() string {
	all := make([]string, len(r.Problems))
	for i, p := range r.Problems {
		all[i] = p.Message
	}
	return strings.Join(all, " ")
}

// Refused is not nil when these records answer another question than the one that was asked, because it
// names a value or a record that does not exist. A program would take them for the answer. address are
// the problems with the address itself. A record that cannot be opened, pinned or counted from is none of
// these, since the list is the same without it.
func (r Result) Refused(address ...Problem) *Refusal {
	ask := []string{"like", "reaches", "behind", "within"}
	for _, p := range r.Problems {
		if p.Allowed != nil || slices.Contains(ask, strings.TrimPrefix(p.Param, r.Schema.Prefix)) {
			address = append(slices.Clone(address), p)
		}
	}
	return Refuse(address...)
}

// Refuse makes one from what is wrong with a question. It leaves out problems of the records and
// what could be honored in another way. It is nil when nothing is left.
func Refuse(problems ...Problem) *Refusal {
	var r Refusal
	for _, p := range problems {
		if p.Param != "" {
			r.Problems = append(r.Problems, p)
		}
	}
	if len(r.Problems) == 0 {
		return nil
	}
	return &r
}
