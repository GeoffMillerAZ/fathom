package main

// sqlkit.go -- the SQL kit for extract -rows (LX-49): table definitions and the exact-core query views for SQLite
// and DuckDB, printed by `fathom-lang rows`. The kit is text: the library runs no engine and reads no files here.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// kitType is a column's SQL type class.
type kitType int

const (
	kitText kitType = iota
	kitInt
	kitBool // loaded as INTEGER 0 or 1
)

// kitColumn is one column of a row table: Name in SQL, Field the row's JSON field, and ZeroUnknown when a zero in
// the field means unknown and loads as NULL (E4: a line or end line of 0).
type kitColumn struct {
	Name, Field string
	Type        kitType
	ZeroUnknown bool
}

// kitTable is the view over one row kind. Omit names the row fields the table leaves out on purpose.
type kitTable struct {
	Name string
	Kind view.RowKind
	Cols []kitColumn
	Omit []string
}

func col(name string, t kitType) kitColumn { return kitColumn{Name: name, Field: name, Type: t} }
func colAs(name, field string, t kitType) kitColumn {
	return kitColumn{Name: name, Field: field, Type: t}
}
func lineCol(name string) kitColumn {
	return kitColumn{Name: name, Field: name, Type: kitInt, ZeroUnknown: true}
}

// kitTables is the one definition of the kit's tables (E8). TestSQLKitMatchesRowsSchema holds it to
// rows.schema.json: every column is a field of its row kind with the matching type, and every field is a column or
// named in Omit.
var kitTables = []kitTable{
	{Name: "rows_file", Kind: view.KindFile, Cols: []kitColumn{
		col("path", kitText), col("error", kitText), col("dialect", kitText), col("language", kitText),
		col("skipped", kitText), col("level", kitText),
		// E5: the reader's own failure report, not a promise that every construct was read.
		colAs("reader_failed", "incomplete", kitBool), col("has_result", kitBool),
	}, Omit: []string{"row", "null_arrays",
		// The syntax count stays in rows_raw; rows_syntax_error lists the positions.
		"syntax_error_count", "structure",
		// LX-54s: the typed engine stop stays in rows_raw.
		"stop"}},
	{Name: "rows_symbol", Kind: view.KindSymbol, Cols: []kitColumn{
		col("path", kitText), col("i", kitInt), col("key", kitText), col("name", kitText), col("package", kitText),
		col("kind", kitText), col("canonical", kitText), lineCol("line"), lineCol("end_line"),
		col("signature", kitText), col("tier", kitText),
	}, Omit: []string{
		"row",
		// The Q14 view projects its fingerprint fields from rows_raw.
		"body_fingerprint", "body_token_count", "signature_fingerprint", "signature_shape_fingerprint", "byte_fingerprint", "context", "node", "fingerprint_withheld",
		// LP2-40 visibility remains available in rows_raw.
		"visibility", "visibility_unknown",
		// LX-6 doc spans remain available in rows_raw.
		"doc_line", "doc_end_line",
	}},
	{Name: "rows_reference", Kind: view.KindReference, Cols: []kitColumn{
		col("path", kitText), col("i", kitInt), col("from", kitText), col("to", kitText), col("to_key", kitText),
		col("edge", kitText), col("raw", kitText), col("strategy", kitText), lineCol("line"),
		col("to_i", kitInt), col("from_i", kitInt), col("to_key_reason", kitText),
	}, Omit: []string{"row", "lines",
		// LX-55b operand ranges remain available in rows_raw.
		"range", "range_withheld"}}, // lines are the site rows
	{Name: "rows_unresolved", Kind: view.KindUnresolved, Cols: []kitColumn{
		col("path", kitText), col("i", kitInt), col("from", kitText), col("edge", kitText), col("raw", kitText),
		col("reason", kitText), lineCol("line"), col("from_i", kitInt),
	}, Omit: []string{"row", "range", "range_withheld"}}, // LX-55b ranges remain in rows_raw
	{Name: "rows_fact", Kind: view.KindFact, Cols: []kitColumn{
		col("path", kitText), col("i", kitInt), col("entity", kitText), col("key", kitText), col("value", kitText),
		lineCol("line"), col("entity_i", kitInt),
	}, Omit: []string{"row", "range", "range_withheld"}}, // LX-55b ranges remain in rows_raw
	{Name: "rows_note", Kind: view.KindNote, Cols: []kitColumn{
		col("path", kitText), col("i", kitInt), col("note", kitText),
	}, Omit: []string{"row"}},
	{Name: "rows_site", Kind: view.KindSite, Cols: []kitColumn{
		col("path", kitText), col("i", kitInt), col("reference_i", kitInt), lineCol("line"),
	}, Omit: []string{"row"}},
	{Name: "rows_syntax_error", Kind: view.KindSyntaxError, Cols: []kitColumn{
		col("path", kitText), col("i", kitInt), lineCol("line"), lineCol("column"), lineCol("end_line"),
		col("kind", kitText), col("expected", kitText),
	}, Omit: []string{"row"}},
}

// kitEngines are the engines the kit prints for.
var kitEngines = []string{"sqlite", "duckdb"}

// kitExpr is the engine's expression for one field of the raw line.
func kitExpr(engine string, c kitColumn) string {
	path := "'$." + c.Field + "'"
	var e string
	switch {
	case engine == "duckdb" && c.Type == kitText:
		e = "json_extract_string(line, " + path + ")"
	case engine == "duckdb" && c.Type == kitInt:
		e = "CAST(json_extract_string(line, " + path + ") AS BIGINT)"
	case engine == "duckdb":
		e = "CAST(CAST(json_extract_string(line, " + path + ") AS BOOLEAN) AS INTEGER)"
	default:
		e = "json_extract(line, " + path + ")"
	}
	if c.ZeroUnknown {
		e = "NULLIF(" + e + ", 0)"
	}
	return e
}

func quoteIdent(s string) string { return `"` + s + `"` }

// kitLoad is the engine's load of a rows file into rows_raw(line), one JSON row per line.
func kitLoad(engine, file string) string {
	var b strings.Builder
	switch engine {
	case "duckdb":
		fmt.Fprintf(&b, "CREATE OR REPLACE TABLE rows_raw AS SELECT CAST(json AS VARCHAR) AS line FROM read_ndjson_objects(%s);\n", sqlString(file))
	default:
		// Replace, never append: a second load into one database would repeat every identity.
		b.WriteString("DROP TABLE IF EXISTS rows_raw;\nCREATE TABLE rows_raw (line TEXT NOT NULL);\n")
		b.WriteString("-- Load with the sqlite3 shell (one row per line; 0x1F never occurs unescaped in JSON):\n")
		b.WriteString(".mode ascii\n.separator \"\\037\" \"\\n\"\n")
		fmt.Fprintf(&b, ".import %s rows_raw\n.mode list\n", sqlString(file))
		b.WriteString("-- Or insert each line of the file as one row of rows_raw from a program.\n")
	}
	return b.String()
}

func sqlString(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// kitSchema is the engine's views: one per row kind over the distinct lines of rows_raw (a file given twice exports
// identical lines), the identity check, then the query views.
func kitSchema(engine string) string {
	var b strings.Builder
	for _, t := range kitTables {
		fmt.Fprintf(&b, "CREATE VIEW %s AS SELECT\n", t.Name)
		for i, c := range t.Cols {
			sep := ","
			if i == len(t.Cols)-1 {
				sep = ""
			}
			fmt.Fprintf(&b, "  %s AS %s%s\n", kitExpr(engine, c), quoteIdent(c.Name), sep)
		}
		fmt.Fprintf(&b, "FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract_string(line, '$.row') = '%s';\n", t.Kind)
	}
	b.WriteString(kitIdentityDuplicates)
	if engine == "sqlite" {
		// SQLite has json_extract only; DuckDB has both.
		s := b.String()
		b.Reset()
		b.WriteString(strings.ReplaceAll(s, "json_extract_string(line, ", "json_extract(line, "))
	}
	for _, q := range kitQueries {
		fmt.Fprintf(&b, "-- %s %s\nCREATE VIEW %s AS\n%s;\n", q.ID, q.Title, q.View, strings.TrimSpace(q.SQL))
	}
	b.WriteString(kitIdenticalGoBodies(engine))
	return b.String()
}

// kitIdentityDuplicates lists every (path, row, i) that more than one distinct line carries. Every position join is
// on (path, i), so answers are exact only when this view is empty.
const kitIdentityDuplicates = `-- (path, row, i) carried by more than one distinct line; answers are exact only when this view is empty
CREATE VIEW rows_identity_duplicates AS
SELECT json_extract_string(line, '$.path') AS path, json_extract_string(line, '$.row') AS "row",
  CAST(json_extract_string(line, '$.i') AS BIGINT) AS i, count(*) AS copies
FROM (SELECT DISTINCT line FROM rows_raw)
WHERE json_extract_string(line, '$.row') <> 'header'
GROUP BY 1, 2, 3 HAVING count(*) > 1;
`

// kitQuery is one exact-core query, shipped as a view. Every answer row carries lower_bound: 1 when the answer may
// miss rows because a file in its scope was not fully read (E6).
type kitQuery struct {
	ID, View, Title, SQL string
}

// fileStopped is 1 for a file whose answer may be short: the reader reported a failure, skipped the file, or the
// file has no result (E6a). The scope of an answer is the files in the export: a file absent from it is not seen.
const fileStopped = `(f.reader_failed = 1 OR f.skipped <> '' OR f.has_result = 0)`

var kitQueries = []kitQuery{
	{ID: "SCOPE", View: "rows_scope", Title: "lower_bound for answers whose scope is the whole export", SQL: `
SELECT CASE WHEN EXISTS (SELECT 1 FROM rows_file f WHERE ` + fileStopped + `) THEN 1 ELSE 0 END AS lower_bound`},
	{ID: "Q8", View: "q8_name_match", Title: "references whose target text equals a name (E7: a text match, not resolution); filter WHERE match = ?", SQL: `
SELECT r.path, r.i AS reference_i, r.from_i, r."from" AS from_key, r."to" AS "match", r.edge, r.line,
  (SELECT lower_bound FROM rows_scope) AS lower_bound
FROM rows_reference r`},
	{ID: "Q9", View: "q9_same_file_fan_in", Title: "per symbol, same-file references whose to_i is the symbol, and their sites", SQL: `
WITH refs AS MATERIALIZED (SELECT path, i, to_i, "to" FROM rows_reference),
site_counts AS (
  SELECT path, reference_i, count(*) AS n FROM rows_site GROUP BY path, reference_i
), incoming AS (
  SELECT r.path, r.to_i, count(*) AS n, CAST(sum(coalesce(x.n, 0)) AS BIGINT) AS sites
  FROM refs r LEFT JOIN site_counts x ON x.path = r.path AND x.reference_i = r.i
  WHERE r.to_i IS NOT NULL GROUP BY r.path, r.to_i
), ambiguous AS MATERIALIZED (
  SELECT DISTINCT path, "to" AS target FROM refs WHERE to_i IS NULL
), stopped AS (SELECT DISTINCT path FROM rows_file f WHERE ` + fileStopped + `)
SELECT s.path, s.i, s.key, s.name, coalesce(a.n, 0) AS "references", coalesce(a.sites, 0) AS sites,
  CASE WHEN f.path IS NOT NULL OR k.path IS NOT NULL OR n.path IS NOT NULL THEN 1 ELSE 0 END AS lower_bound
FROM rows_symbol s
LEFT JOIN incoming a ON a.path = s.path AND a.to_i = s.i
LEFT JOIN stopped f ON f.path = s.path
LEFT JOIN ambiguous k ON k.path = s.path AND k.target = s.key
LEFT JOIN ambiguous n ON n.path = s.path AND n.target = s.name`},
	{ID: "Q10", View: "q10_same_file_fan_out", Title: "per symbol, references it makes (from_i), bound to a same-file symbol and unbound apart", SQL: `
WITH refs AS MATERIALIZED (SELECT path, from_i, to_i, "from" FROM rows_reference),
outgoing AS (
  SELECT path, from_i, count(to_i) AS bound, count(*) - count(to_i) AS unbound
  FROM refs WHERE from_i IS NOT NULL GROUP BY path, from_i
), uncertain AS (
  SELECT path FROM rows_file f WHERE ` + fileStopped + `
  UNION
  SELECT path FROM refs WHERE from_i IS NULL AND "from" <> ''
)
SELECT s.path, s.i, s.key, s.name, coalesce(a.bound, 0) AS bound, coalesce(a.unbound, 0) AS unbound,
  CASE WHEN u.path IS NOT NULL THEN 1 ELSE 0 END AS lower_bound
FROM rows_symbol s
LEFT JOIN outgoing a ON a.path = s.path AND a.from_i = s.i
LEFT JOIN uncertain u ON u.path = s.path`},
	{ID: "Q11", View: "q11_symbol_span", Title: "symbols by known span, largest first; unknown spans are counted per file in q11_unknown_span", SQL: `
SELECT s.path, s.i, s.key, s.name, s.end_line - s.line + 1 AS span,
  CASE WHEN (SELECT lower_bound FROM rows_scope) = 1
    OR EXISTS (SELECT 1 FROM rows_symbol u WHERE u.line IS NULL OR u.end_line IS NULL OR u.end_line < u.line)
  THEN 1 ELSE 0 END AS lower_bound
FROM rows_symbol s WHERE s.line > 0 AND s.end_line >= s.line`},
	{ID: "Q11u", View: "q11_unknown_span", Title: "per file, symbols whose span is unknown", SQL: `
SELECT u.path, count(*) AS unknown_span FROM rows_symbol u
WHERE u.line IS NULL OR u.end_line IS NULL OR u.end_line < u.line GROUP BY u.path`},
	{ID: "Q12", View: "q12_unresolved_by_reason", Title: "unresolved references per reason", SQL: `
SELECT u.reason, count(*) AS unresolved, (SELECT lower_bound FROM rows_scope) AS lower_bound
FROM rows_unresolved u GROUP BY u.reason`},
	{ID: "Q13", View: "q13_file_status", Title: "files with a reader failure, a skip, no result, or unresolved references", SQL: `
SELECT f.path, f.reader_failed, f.skipped, 1 - f.has_result AS unread,
  (SELECT count(*) FROM rows_unresolved u WHERE u.path = f.path) AS unresolved, 0 AS lower_bound
FROM rows_file f
WHERE f.reader_failed = 1 OR f.skipped <> '' OR f.has_result = 0
  OR EXISTS (SELECT 1 FROM rows_unresolved u WHERE u.path = f.path)`},
}

// Q14 reads Go candidates by position. Distinct input lines collapse verbatim
// reloads, while conflicting identities withhold the query altogether.
func kitIdenticalGoBodies(engine string) string {
	// DuckDB casts strings and rounds fractions, so check the JSON type
	// before converting. On both engines an invalid count stays unknown.
	count := `CASE WHEN typeof(json_extract(line, '$.body_token_count')) = 'integer'
      AND json_type(line, '$.body_token_count') = 'integer'
      THEN json_extract(line, '$.body_token_count') END`
	if engine == "duckdb" {
		count = `CASE WHEN json_type(line, '$.body_token_count') IN ('BIGINT', 'UBIGINT')
      THEN TRY_CAST(json_extract_string(line, '$.body_token_count') AS BIGINT) END`
	}
	text := func(field string) string { return kitExpr(engine, col(field, kitText)) }
	return fmt.Sprintf(`-- Q14 token-identical Go bodies of at least 50 normalized tokens. Judge whether to remove duplication.
CREATE VIEW q14_identical_go_bodies AS
WITH go_files AS MATERIALIZED (SELECT path FROM rows_file WHERE dialect = 'go'),
bodies AS (
  SELECT f.path, %s AS i, %s AS "key",
    %s AS body_fingerprint,
    %s AS body_token_count
  FROM (SELECT DISTINCT line FROM rows_raw) r
  JOIN go_files f ON f.path = %s
  WHERE %s = 'symbol' AND %s <> ''
), grouped AS (
  SELECT *, count(*) OVER (PARTITION BY body_fingerprint, body_token_count) AS member_count
  FROM bodies WHERE body_token_count >= 50
)
SELECT path, i, "key", body_fingerprint, body_token_count, member_count,
  CASE WHEN (SELECT lower_bound FROM rows_scope) = 1
    OR EXISTS (SELECT 1 FROM bodies WHERE body_token_count IS NULL OR body_token_count <= 0)
  THEN 1 ELSE 0 END AS lower_bound
FROM grouped
WHERE member_count >= 2 AND NOT EXISTS (SELECT 1 FROM rows_identity_duplicates);
`, kitExpr(engine, col("i", kitInt)), text("key"), text("body_fingerprint"), count,
		text("path"), text("row"), text("body_fingerprint"))
}

// kitScript is what `fathom-lang rows` prints: the load, then the views.
func kitScript(engine, file string) string {
	return fmt.Sprintf("-- fathom-lang SQL kit, rows version %d, engine %s (provisional)\n"+
		"-- Joins are on (path, i). Answers are exact only when rows_identity_duplicates is empty.\n%s%s", view.RowsVersion, engine, kitLoad(engine, file), kitSchema(engine))
}

const rowsUsage = `usage:
  fathom-lang rows [-engine sqlite|duckdb] [-file PATH]

rows (provisional) prints the SQL kit for the output of extract -rows: the load of
the rows file named by -file (default rows.jsonl) into rows_raw, one view per row
kind, and the query views. Both kits include Q14 for token-identical Go
bodies of at least 50 normalized tokens. The command reads no files and runs no
engine.
`

// cmdRows prints the SQL kit (D5: a verb of its own, which reads no files).
func cmdRows(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("rows", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	engine := fs.String("engine", "sqlite", "sqlite or duckdb")
	file := fs.String("file", "rows.jsonl", "the rows file the load statements read")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := io.WriteString(out, rowsUsage)
			return err
		}
		return usageError{errors.New("invalid rows flags; see fathom-lang rows -h")}
	}
	if fs.NArg() != 0 {
		return usageError{errors.New("rows takes no arguments")}
	}
	switch *engine {
	case "sqlite", "duckdb":
	default:
		return usageError{fmt.Errorf("rows -engine %q: want sqlite or duckdb", *engine)}
	}
	_, err := io.WriteString(out, kitScript(*engine, *file))
	return err
}
