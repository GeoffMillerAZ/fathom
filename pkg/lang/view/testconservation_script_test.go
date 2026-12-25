package view

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func scriptSides(old, now string) []TestSource {
	return []TestSource{{Path: "a.test.ts", Old: []byte(old), New: []byte(now)}}
}

func TestReadScriptTestConservationUnknowns(t *testing.T) {
	const two = "describe('g', () => { it('a', () => { f(1) }); it('b', () => { f(2) }) })\n"
	for _, c := range []struct{ name, old, new, reason string }{
		{"computed title", two, "const n = 'b'\ndescribe('g', () => { it('a', () => { f(1) }); it(`${n}`, () => { f(3) }) })\n", TestsTitleComputed},
		{"each table", two, "describe('g', () => { it('a', () => { f(1) }); it.each([1])('b', () => { f(3) }) })\n", TestsTitleComputed},
		{"imported it", two, "import { it } from './helpers'\ndescribe('g', () => { it('a', () => { f(1) }) })\n", TestsBindingUnread},
		{"shadowed it", two, "const it = base.extend({})\ndescribe('g', () => { it('a', () => { f(1) }) })\n", TestsBindingUnread},
		{"repeated title", two, "describe('g', () => { it('a', () => {}); it('a', () => {}); it('b', () => { f(2) }) })\n", TestsTitleRepeated},
		{"conditional skip", two, "describe('g', () => { it.skipIf(ci)('a', () => { f(1) }); it('b', () => { f(2) }) })\n", TestsSkipUnread},
		{"chosen it", two, "describe('g', () => { (slow ? it : it.skip)('a', () => { f(1) }) })\n", TestsBindingUnread},
		{"under an if", "if (win) { it('a', () => { f(1) }) }\n", "", TestsDeclaredConditionally},
		{"wrapped test", two, "describe('g', () => { it('a', wrap(() => { f(1) })); it('b', () => { f(2) }) })\n", TestsCallbackUnread},
		{"named group", two, "describe('g', suite)\n", TestsCallbackUnread},
		{"wrapped group", two, "describe('g', withDb(() => { it('a', () => { f(1) }) }))\n", TestsCallbackUnread},
		{"imported helper", two, "import { run } from './common'\ndescribe('g', () => { run(x) })\n", TestsDeclaredElsewhere},
		{"syntax error", two, "describe(", TestsUnparsed},
	} {
		got := readScriptTestConservation(context.Background(), scriptSides(c.old, c.new), nil)
		if len(got.Removed)+len(got.Skipped)+len(got.Weakened)+len(got.Renamed) != 0 ||
			!slices.ContainsFunc(got.Unknown, func(u ReviewSectionUnknown) bool { return u.Reason == c.reason }) {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
}

// An unread entry that was there before is not what a removed test became.
func TestReadScriptTestConservationKeptTable(t *testing.T) {
	const table = "it.each([1])('t %s', () => { f(0) })\n"
	got := readScriptTestConservation(context.Background(),
		scriptSides(table+"it('a', () => { f(1) })\n", table), nil)
	if len(got.Removed) != 1 || len(got.Unknown) != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestReadScriptTestConservationPrintsNoTitle(t *testing.T) {
	got := readScriptTestConservation(context.Background(), scriptSides(
		"it('zz-title', () => { expect(1).toBe(1) })\nit('zz-other', () => { g() })\n",
		"it('zz-title', () => {})\n"), nil)
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Removed) != 1 || len(got.Weakened) != 1 || strings.Contains(string(raw), "zz-") {
		t.Errorf("got %s", raw)
	}
}

func TestReadScriptTestConservationHomes(t *testing.T) {
	const src = "it('a', () => { f(1) })\n"
	got := readScriptTestConservation(context.Background(), scriptSides(src, ""),
		[]TestSource{{Path: "b.test.ts", New: []byte(src)}})
	if len(got.Renamed) != 1 || got.Renamed[0].New.Path != "b.test.ts" || len(got.Removed) != 0 {
		t.Errorf("got %+v", got)
	}
}
