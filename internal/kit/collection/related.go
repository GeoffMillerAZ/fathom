// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"fmt"
	"slices"
	"unicode"
	"unicode/utf8"
)

// Relation is a kind of link between two records of one collection, said from both sides. Both
// are words that a sentence can be made with: "Checkout needs 4 services and is needed by 2."
type Relation struct {
	Name string // as in Link.Relation: "needs"
	Back string // the same link seen from the other record: "is needed by"
	// Waits says that a record cannot start before those that it is linked to have ended, as
	// a step of a build waits for the steps before it. A trace then knows what waited on what.
	Waits bool
}

// Relation returns the relation with this name, and whether the collection declares it.
func (s Schema) Relation(name string) (Relation, bool) {
	i := slices.IndexFunc(s.Relations, func(r Relation) bool { return r.Name == name })
	if i < 0 {
		return Relation{}, false
	}
	return s.Relations[i], true
}

func (c Config[T]) checkRelations(fail func(string, ...any)) {
	if len(c.Relations) > 0 && c.Links == nil {
		fail("Relations needs Links, which has the links themselves")
	}
	seen := map[string]bool{}
	for _, r := range c.Relations {
		switch {
		case r.Name == "" || r.Back == "":
			fail("a relation needs a Name and a Back, such as \"needs\" and \"is needed by\"")
		case seen[r.Name]:
			fail("the relation %q is declared twice", r.Name)
		}
		seen[r.Name] = true
	}
}

// way is one of the three questions about how records are connected.
type way uint8

const (
	reaches way = iota // from which links lead to it
	behind             // to which links lead from it
	within             // which are a part of it
)

// WithReaches keeps the records that lead to this one by their links, directly or through
// others: everything that needs it. An empty id lets go of that.
func (q Query) WithReaches(id string) Query { q = q.clone(); q.Reaches, q.Page = id, 0; return q }

// WithBehind keeps the records that this one leads to, directly or through others: everything
// that it needs. An empty id lets go of that.
func (q Query) WithBehind(id string) Query { q = q.clone(); q.Behind, q.Page = id, 0; return q }

// WithWithin keeps the records that are a part of this one, at any depth. An empty id lets go
// of that.
func (q Query) WithWithin(id string) Query { q = q.clone(); q.Within, q.Page = id, 0; return q }

// WithTitled keeps the records with exactly this title, such as every run of one step. An empty
// title lets go of that.
func (q Query) WithTitled(title string) Query { q = q.clone(); q.Titled, q.Page = title, 0; return q }

// WithLike keeps every record that is the same kind of thing as this one: with the same title, or
// what the collection calls the same. An empty id lets go of that.
func (q Query) WithLike(id string) Query { q = q.clone(); q.Like, q.Page = id, 0; return q }

// WithWhen keeps the records that started in a part of the week. The zero Week lets go of that.
func (q Query) WithWhen(w Week) Query { q = q.clone(); q.When, q.Page = w, 0; return q }

// Around is one thing that a list keeps because of how its records are connected or called.
type Around struct {
	Label, Title string // "Needs", "Postgres"
	Without      Query  // the list without it
}

// related marks the records that pass these questions, or returns nil when none is asked.
// A question about a record that does not exist is dropped, and the reader is told.
func (l *look[T]) related(q *Query, res *Result) []bool {
	s := l.c.schema
	var keep []bool
	to, from := "Leads to", "Reached from"
	if len(s.Relations) == 1 { // the one word that every link is
		to, from = upper(s.Relations[0].Name), upper(s.Relations[0].Back)
	}
	for _, ask := range []struct {
		way          way
		id           *string
		param, label string
		without      Query
	}{{reaches, &q.Reaches, "reaches", to, q.WithReaches("")}, {behind, &q.Behind, "behind", from, q.WithBehind("")}, {within, &q.Within, "within", "Part of", q.WithWithin("")}} {
		if *ask.id == "" {
			continue
		}
		of, ok := l.at(*ask.id)
		if !ok {
			res.Problems = append(res.Problems, Problem{Param: s.Prefix + ask.param, Message: fmt.Sprintf("There is no %s %q.", s.One, *ask.id)})
			*ask.id = ""
			continue
		}
		res.Around = append(res.Around, Around{Label: ask.label, Title: l.c.title(l.items[of]), Without: ask.without})
		found := l.follow(of, ask.way)
		if keep == nil {
			keep = found
			continue
		}
		for i := range keep {
			keep[i] = keep[i] && found[i]
		}
	}
	and := func(a Around, passes func(T) bool) {
		res.Around = append(res.Around, a)
		if keep == nil {
			keep = slices.Repeat([]bool{true}, len(l.items))
		}
		for i, it := range l.items {
			keep[i] = keep[i] && passes(it)
		}
	}
	if q.Titled != "" {
		and(Around{Label: "Title", Title: q.Titled, Without: q.WithTitled("")}, func(it T) bool { return l.c.title(it) == q.Titled })
	}
	if of, ok := l.at(q.Like); ok {
		same := l.c.same(l.items[of])
		and(Around{Label: "Like", Title: same, Without: q.WithLike("")}, func(it T) bool { return l.c.same(it) == same })
	} else if q.Like != "" {
		res.Problems = append(res.Problems, Problem{Param: s.Prefix + "like", Message: fmt.Sprintf("There is no %s %q.", s.One, q.Like)})
		q.Like = ""
	}
	if q.When != (Week{}) {
		title := q.When.Text()
		if res.Mixed {
			title += " in UTC"
		}
		and(Around{Label: "When", Title: title, Without: q.WithWhen(Week{})}, func(it T) bool {
			at := l.c.StartOf(it)
			return !at.IsZero() && q.When.Holds(at.In(res.Zone))
		})
	}
	return keep
}

// follow marks everything that can be reached from one record in one way, and not the record
// itself.
func (l *look[T]) follow(from int, w way) []bool {
	next := make([][]int, len(l.items))
	for i, it := range l.items {
		if w == within {
			if l.c.cfg.Parent == nil {
				break
			}
			if p, ok := l.at(l.c.cfg.Parent(it)); ok {
				next[p] = append(next[p], i)
			}
			continue
		}
		if l.c.cfg.Links == nil {
			break
		}
		for _, link := range l.c.cfg.Links(it) {
			to, ok := l.at(link.RecordID)
			if _, declared := l.c.schema.Relation(link.Relation); !ok || !declared {
				continue
			}
			if w == reaches {
				next[to] = append(next[to], i)
			} else {
				next[i] = append(next[i], to)
			}
		}
	}
	found, todo := make([]bool, len(l.items)), []int{from}
	for len(todo) > 0 {
		at := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, n := range next[at] {
			if !found[n] && n != from {
				found[n] = true
				todo = append(todo, n)
			}
		}
	}
	return found
}

// connected reports whether the selected record has a picture of its connections: the
// collection declares how its records belong together, and this one belongs to something.
func (s Schema) connected() bool { return len(s.Relations) > 0 || s.Nested }

func upper(s string) string {
	first, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(first)) + s[n:]
}

// Inside are the records of All that are a part of one, at any depth. All has them while a record is
// selected.
func (r Result) Inside(id string) (out []Row) {
	kids := map[string][]int{}
	for i, x := range r.All {
		if x.Parent != "" {
			kids[x.Parent] = append(kids[x.Parent], i)
		}
	}
	seen := map[string]bool{id: true}
	for todo := []string{id}; len(todo) > 0; todo = todo[1:] {
		for _, i := range kids[todo[0]] {
			if x := r.All[i]; !seen[x.ID] {
				seen[x.ID] = true
				out, todo = append(out, x), append(todo, x.ID)
			}
		}
	}
	return out
}

// Loose are the links that a picture of the relations does not show in full: those of a relation that is
// not declared, those that lead to no record here, and those with a note. All has the records while one is
// selected.
func (r Result) Loose(links []Link) (out []Link) {
	for _, l := range links {
		declared := slices.ContainsFunc(r.Schema.Relations, func(x Relation) bool { return x.Name == l.Relation })
		if !declared || l.Note != "" || l.RecordID == "" || !slices.ContainsFunc(r.All, func(x Row) bool { return x.ID == l.RecordID }) {
			out = append(out, l)
		}
	}
	return out
}
