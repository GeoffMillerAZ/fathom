package extractor

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSQLRoutines(t *testing.T) {
	e, err := NewTSExtractor("sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, src string
		want      []string
		why       string
	}{
		{"void", "CREATE FUNCTION touch() RETURNS void AS $$ SELECT 1; $$ LANGUAGE sql;", []string{"SQLFunction touch 1"}, ""},
		{"bool", "CREATE OR REPLACE FUNCTION s.ok(a int) RETURNS bool LANGUAGE sql AS 'select true';", []string{"SQLFunction ok 1"}, ""},
		{"returns table", "CREATE FUNCTION rows() RETURNS TABLE (id int, n text) AS $f$ SELECT 1, ''; $f$ LANGUAGE sql;", []string{"SQLFunction rows 1"}, ""},
		{"procedure", "CREATE PROCEDURE app.archive(d date) LANGUAGE plpgsql AS $$ BEGIN NULL; END $$;\nCREATE TABLE t (id int);", []string{"SQLFunction archive 1", "SQLColumn id 2", "SQLTable t 2"}, ""},
		{"quoted", "-- CREATE FUNCTION no()\n/* /* CREATE FUNCTION no() */ */\nSELECT 'CREATE FUNCTION no()';\nDO $$ BEGIN CREATE FUNCTION no(); END $$;\nCREATE\n  FUNCTION \"S\".\"Do It\"() RETURNS int LANGUAGE sql RETURN 1;", []string{`SQLFunction "Do It" 5`}, ""},
		{"atomic", "CREATE PROCEDURE p() LANGUAGE sql BEGIN ATOMIC SELECT CASE WHEN true THEN 1 END; END;\nGRANT CREATE PROCEDURE TO someone;", []string{"SQLFunction p 1"}, ""},
		{"delimiter", "DELIMITER $$\nCREATE DEFINER=`u`@`%` PROCEDURE a() BEGIN SELECT 1; END $$\nCREATE PROCEDURE b() BEGIN END $$\nDELIMITER ;", []string{"SQLFunction a 2", "SQLFunction b 3"}, ""},
		{"copy data", "COPY t (a) FROM stdin;\nit's\n\\.\nCREATE FUNCTION f() RETURNS int AS '1' LANGUAGE sql;", []string{"SQLFunction f 4"}, ""},
		{"after a broken table", "CREATE TABLE IF NOT EXISTS s.c();\nCREATE FUNCTION f() RETURNS VOID AS '$libdir/m', 'f' LANGUAGE C;", []string{"SQLTable c 1", "SQLFunction f 2"}, ""},
		{"transaction", "CREATE PROCEDURE p AS BEGIN TRAN\nUPDATE t SET a = 1\nCOMMIT\nGO\nCREATE TABLE u (id int);", []string{"SQLFunction p 1", "SQLColumn id 5", "SQLTable u 5"}, ""},
		{"transaction in a block", "CREATE PROCEDURE p AS BEGIN\nBEGIN DISTRIBUTED TRANSACTION\nCOMMIT\nEND\nCREATE TABLE u (id int);", []string{"SQLFunction p 1", "SQLColumn id 5", "SQLTable u 5"}, ""},
		{"open block before GO", "CREATE PROCEDURE p AS BEGIN\nSELECT 1\nGO\nCREATE TABLE u (id int);", []string{"SQLFunction p 1", "SQLColumn id 4", "SQLTable u 4"}, "line 1"},
		{"open block", "SELECT 1;\nCREATE PROCEDURE p AS BEGIN\nSELECT 1", []string{"SQLFunction p 2"}, "line 2"},
		{"template name", "CREATE FUNCTION @extschema@.f() RETURNS int AS '1' LANGUAGE sql;\nCREATE FUNCTION g() RETURNS int AS '1' LANGUAGE sql;", []string{"SQLFunction g 2"}, "line 1"},
		{"unknown modifier", "CREATE SHINY FUNCTION f() RETURNS int AS '1' LANGUAGE sql;", nil, "line 1"},
		{"open quote", "SELECT 1;\nSELECT 'x;\nCREATE FUNCTION f() RETURNS int;", nil, "line 2"},
		{"ambiguous backslash", "SELECT 'a\\';\nCREATE FUNCTION f() RETURNS int AS $$1$$;\nSELECT 'b';", []string{"SQLFunction f 2"}, "line 1"},
	} {
		nodes, why, err := e.ExtractReport("svc", "a.sql", []byte(tc.src))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, n := range nodes {
			got = append(got, fmt.Sprintf("%s %s %d", n.Kind, n.Name, n.Line))
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
		if (tc.why == "") != (why == "") || !strings.Contains(why, tc.why) {
			t.Errorf("%s: why %q, want %q", tc.name, why, tc.why)
		}
	}
}
