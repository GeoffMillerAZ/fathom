// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"slices"
	"strings"
)

// Param is one name in an address, which is also the name of a flag.
type Param struct {
	Name   string
	Help   string
	Values []Choice // the choices, or the offered ones when others are valid too
	Kind   Kind     // of a filter, or 0. For a number and for a time the value is a range, such as 30..60, 30.. or ..60
	Many   bool     // may be given more than once
}

// Params lists what an address of these records can say, for somebody who has not seen the page, such as an
// agent. It leaves out what this collection cannot answer.
func (s Schema) Params() []Param {
	var out []Param
	add := func(when bool, name, help string, values ...Choice) {
		if when {
			out = append(out, Param{Name: s.Prefix + name, Help: help, Values: values})
		}
	}
	var views, groups, fields []Choice
	for _, v := range s.Views {
		views = append(views, Choice{Value: string(v)})
	}
	for _, f := range s.Fields {
		c := Choice{Value: f.Key, Label: f.Label}
		fields = append(fields, c)
		if f.Kind.Groupable() {
			groups = append(groups, c)
		}
	}
	lanes := slices.Contains(s.Views, ViewTimeline)
	add(len(views) > 1, "view", "How they are shown", views...)
	add(true, "q", "Words that must all appear in a record")
	out = append(out, s.FilterParams()...)
	add(s.Timed, "from", "The first day or time, such as 2026-01-31 or 2026-01-31T09:30")
	add(s.Timed, "to", "The last day, which is included, or a time")
	add(s.Timed && s.spans, "dates", "The dates are about when something started, and not about when it was going on", Choice{Value: "started"})
	add(s.Timed, "when", "Hours or days of the week, such as mon-fri 9-17, weekend or 22-06")
	add(s.Aside != nil, "all", "Also what is usually left out", Choice{Value: "1"})
	add(true, "sort", "The fields to sort by, with commas between them and a hyphen before one for the largest or newest first", fields...)
	add(len(groups) > 0, "group", "A heading for each value of this field", groups...)
	add(slices.Contains(s.Views, ViewMatrix), "split", "The columns of view=matrix", groups...)
	add(true, "sel", "The ID of one record, to read everything about it")
	add(true, "like", "The ID of a record, for all that are the same kind of thing")
	add(true, "title", "Only records with exactly this title")
	add(len(s.Relations) > 0, "reaches", "The ID of a record, for everything that leads to it")
	add(len(s.Relations) > 0, "behind", "The ID of a record, for everything that it leads to")
	add(s.Nested, "within", "The ID of a record, for everything that is a part of it")
	add(lanes, "since", "The ID of a record from which view=timeline counts its times")
	add(lanes && s.Story, "at", "A moment, such as 2026-01-31T09:30, for what was true then on view=timeline")
	add(lanes, "pin", "The ID of a record that view=timeline keeps in view. The time between those that are pinned is measured")
	if lanes {
		out[len(out)-1].Many = true
	}
	add(lanes, "ask", "What view=timeline says about the record in sel, or about the most important one",
		Choice{Value: string(AskLed), Label: "what led to it, and what it led to"}, Choice{Value: string(AskDays), Label: "what was different from other days"},
		Choice{Value: string(AskBefore), Label: "whether it happened before"}, Choice{Value: string(AskHours), Label: "when it happens"})
	add(lanes, "scale", "How view=timeline turns time into distance",
		Choice{Value: string(ScaleFolded), Label: "without long silences"}, Choice{Value: string(ScaleOrder), Label: "only what came before what"})
	add(true, "page", "Which page of a long list, from 1")
	add(true, "size", "How many records on a page")
	return out
}

// FilterParams are the names of an address that narrow the records by one field each.
func (s Schema) FilterParams() []Param {
	var out []Param
	for _, f := range s.Fields {
		if !f.Kind.Filterable() {
			continue
		}
		help := f.Label
		if f.Unit != "" {
			help += " in " + f.Unit
		}
		if f.Help != "" {
			help += ". " + strings.TrimSuffix(f.Help, ".")
		}
		out = append(out, Param{Name: s.Prefix + "f." + f.Key, Help: help, Values: slices.Clone(f.Choices), Kind: f.Kind, Many: true})
	}
	return out
}
