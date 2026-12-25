package cue_test

import (
	"maps"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

// The door keeps a CUE signature only when it is the field's own label.
func TestSignatureIsTheLabel(t *testing.T) {
	const src = "package app\n\n#Def: {\n\tname?: \"web\"\n\tport!: int\n\t_h: 1\n\t\"a-b\": 2\n}\n"
	res := extract(t, newReader(t, cue.Option()), "app/app.cue", src, "app/app.cue")
	want := map[string]string{"#Def": "#Def", "#Def.name": "name?", "#Def.port": "port!", "#Def._h": "_h"}
	for _, s := range res.Symbols {
		if s.Signature != want[s.Name] {
			t.Errorf("%s: signature %q, want %q", s.Name, s.Signature, want[s.Name])
		}
		delete(want, s.Name)
	}
	if len(want) != 0 {
		t.Errorf("not read: %v", want)
	}

	mod := extract(t, newReader(t, cue.Option()), "cue.mod/module.cue", "module: \"zzval\"\n", "cue.mod/module.cue")
	for _, s := range mod.Symbols {
		if s.Signature != "" {
			t.Errorf("%s: a module path is a value, signature %q", s.Name, s.Signature)
		}
	}
}

// A file read under the timoni dialect keeps the same label signatures.
func TestSignatureIsTheLabelUnderTimoni(t *testing.T) {
	const src = "package main\n\nvalues: {\n\tname?: \"zzval\"\n\tport!: int\n}\n"
	res := extract(t, newReader(t, cue.Option()), "mod/timoni.cue", src, "mod/timoni.cue", "mod/values.cue")
	if res.Dialect != "timoni" {
		t.Fatalf("dialect %q", res.Dialect)
	}
	got := map[string]string{}
	for _, s := range res.Symbols {
		if s.Signature != "" {
			got[s.Name] = s.Signature
		}
	}
	want := map[string]string{"values": "values", "values.name": "name?", "values.port": "port!"}
	if !maps.Equal(got, want) {
		t.Errorf("signatures %v, want %v; symbols %+v", got, want, res.Symbols)
	}
}
