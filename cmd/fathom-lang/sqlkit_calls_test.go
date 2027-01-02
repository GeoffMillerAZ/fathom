package main

import (
	"slices"
	"testing"
)

// One reference can have two sites on the same line. A same-file
// join has no reason, including when loaded into the SQL kit.
func TestSQLKitCallMatchReasons(t *testing.T) {
	root := writeTree(t, map[string]string{
		"Dockerfile":   "FROM alpine:3 AS build\n",
		"compose.yaml": "services:\n  app:\n    image: demo:v1\n    depends_on: [db, missing, missing]\n  db: {}\n",
		"p.cpp":        "void test() {\n v.*(member);\n v.real();\n}\n",
		"u.py":         "def same(): pass\ndef same(): pass\ndef unique(): pass\ndef run():\n    same(); same(); unique(); absent()\n"})
	rows, stderr, code := runCmd(t, "extract", "-rows", "-root", root, "Dockerfile", "compose.yaml", "p.cpp", "u.py")
	if code != 0 {
		t.Fatalf("extract: %d: %s", code, stderr)
	}
	const query = `SELECT r."to", coalesce(r.to_key_reason, 'joined'), coalesce(s.line,-1), count(*)
        FROM rows_reference r JOIN rows_site s ON r.path=s.path AND r.i=s.reference_i
        GROUP BY r."to", r.to_key_reason, s.line ORDER BY r."to"`
	want := []string{"absent|no-file-match|5|1", "alpine|no-file-match|1|1", "alpine:3|external-image|1|1",
		"db|joined|4|1", "demo:v1|strategy-target|3|1",
		"missing|no-file-match|4|2", "same|ambiguous-file-match|5|2", "unique|joined|5|1",
		"v.|no-file-match|-1|1", "v.real|no-file-match|3|1"}
	for _, engine := range kitEngines {
		t.Run(engine, func(t *testing.T) {
			if engine == "duckdb" {
				requireKitDuckDB(t)
			}
			if got := loadKitQuery(t, engine, rows)(query); !slices.Equal(got, want) {
				t.Errorf("reference sites = %v, want %v", got, want)
			}
		})
	}
}
