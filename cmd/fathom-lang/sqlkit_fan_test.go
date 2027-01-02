package main

import (
	"fmt"
	"strings"
	"testing"
)

// A correlated scan rebuilds the DISTINCT JSON input once per symbol.
// Check the plan on the pinned SQLite driver without a wall-clock limit.
func TestSQLKitFanPlan(t *testing.T) {
	db := openKit(t, "")
	for _, view := range []string{"q9_same_file_fan_in", "q10_same_file_fan_out"} {
		plan := queryRows(t, db, "EXPLAIN QUERY PLAN SELECT * FROM "+view)
		for _, step := range plan {
			if strings.Contains(step, "CORRELATED") {
				t.Errorf("%s repeats work per symbol: %s", view, step)
			}
		}
	}
}

// Each group has an incomplete file (E6a), a file with unbound targets
// matching a key or name (E6f), and a clean control. They share a symbol
// identity apart from the path. Duplicate target text must not multiply
// either the symbol or its bound references and sites.
func TestSQLKitGeneratedLowerBounds(t *testing.T) {
	var rows strings.Builder
	var want []string
	for i := range 50 {
		name := fmt.Sprintf("S%d", i)
		key := "pkg." + name
		bound, sites := i%4+1, i%5
		for _, kind := range []string{"ambiguous", "clean", "incomplete"} {
			path := fmt.Sprintf("%02d/%s.go", i, kind)
			stopped := kind == "incomplete"
			fmt.Fprintf(&rows, `{"row":"file","path":%q,"skipped":"","incomplete":%t,"has_result":true}`+"\n", path, stopped)
			fmt.Fprintf(&rows, `{"row":"symbol","path":%q,"i":0,"key":%q,"name":%q}`+"\n", path, key, name)
			for r := range bound {
				fmt.Fprintf(&rows, `{"row":"reference","path":%q,"i":%d,"from_i":0,"to_i":0,"to":%q}`+"\n", path, r, key)
				for j := range sites {
					fmt.Fprintf(&rows, `{"row":"site","path":%q,"i":%d,"reference_i":%d}`+"\n", path, r*sites+j, r)
				}
			}
			unbound, lowerIn, lowerOut := 0, 0, 0
			switch kind {
			case "ambiguous":
				unbound, lowerIn = 2+i%4, 1
				for j := range unbound {
					target := key
					if i%3 == 1 || i%3 == 2 && j%2 == 1 {
						target = name
					}
					fmt.Fprintf(&rows, `{"row":"reference","path":%q,"i":%d,"from_i":0,"to":%q}`+"\n", path, bound+j, target)
				}
			case "incomplete":
				lowerIn, lowerOut = 1, 1
			}
			want = append(want, fmt.Sprintf("%s|%d|%d|%d|%d|%d|%d", path, bound, bound*sites, lowerIn, bound, unbound, lowerOut))
		}
	}
	for _, engine := range kitEngines {
		t.Run(engine, func(t *testing.T) {
			if engine == "duckdb" {
				requireKitDuckDB(t)
			}
			query := loadKitQuery(t, engine, rows.String())
			if engine == "duckdb" {
				types := query(`SELECT DISTINCT typeof("references"), typeof(sites) FROM q9_same_file_fan_in`)
				if len(types) != 1 || types[0] != "BIGINT|BIGINT" {
					t.Errorf("Q9 count types changed: %v", types)
				}
			}
			got := query(`SELECT a.path, a."references", a.sites, a.lower_bound, b.bound, b.unbound, b.lower_bound
FROM q9_same_file_fan_in a JOIN q10_same_file_fan_out b ON a.path=b.path AND a.i=b.i ORDER BY a.path`)
			if len(got) != len(want) {
				t.Fatalf("got %d symbols, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("got %q, want %q", got[i], want[i])
				}
			}
			t.Logf("B6 %s: 50 reader failures, 50 ambiguous targets, 50 controls", engine)
		})
	}
}
