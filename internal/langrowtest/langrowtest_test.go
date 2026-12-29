package langrowtest

import "testing"

func TestDepsHeaderIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, suffix string
		ok           bool
	}{
		{"old", "", true},
		{"new", `,"schema":"deps-rows","tier":"provisional"`, true},
		{"wrong schema", `,"schema":"rows","tier":"provisional"`, false},
		{"wrong tier", `,"schema":"deps-rows","tier":"stable"`, false},
		{"schema alone", `,"schema":"deps-rows"`, false},
		{"tier alone", `,"tier":"provisional"`, false},
		{"null", `,"schema":null,"tier":"provisional"`, false},
		{"unknown", `,"unknown":true`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := DepsFiles([]string{`{"row":"header","rows_version":2,"schema_version":1` + tc.suffix + `}`})
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestDepsRebuildLegacyAndIdentifiedRows(t *testing.T) {
	file := `{"row":"file","path":"a.go","dialect":"go","measured":true,"trusted":true,"complete":true}`
	edge := `{"row":"edge","path":"a.go","i":0,"from":"a.go","kind":"import","raw":"x","to":"go:x","resolution":"runtime","version":"","line":1,"provenance":"builtin"}`
	old := `{"row":"header","rows_version":2,"schema_version":1}`
	identified := `{"row":"header","rows_version":2,"schema_version":1,"schema":"deps-rows","tier":"provisional"}`
	a, err := DepsRebuild([]string{old, file, edge})
	if err != nil {
		t.Fatal(err)
	}
	b, err := DepsRebuild([]string{identified, file, edge})
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatalf("rebuilt documents differ:\n%s\n%s", a, b)
	}
}
