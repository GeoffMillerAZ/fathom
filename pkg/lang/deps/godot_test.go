package deps

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"
)

func readGodotFixture(t *testing.T, files map[string]string, name string) FileDeps {
	t.Helper()
	repo := fstest.MapFS{}
	for p, body := range files {
		repo[p] = &fstest.MapFile{Data: []byte(body)}
	}
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFile(context.Background(), repo, Input{Path: name}, repo[name].Data)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func godotSummary(f FileDeps) []string {
	out := []string{}
	for _, e := range f.Edges {
		out = append(out, fmt.Sprintf("%d %s %s", e.Line, e.Resolution, e.To))
	}
	for _, u := range f.Unknowns {
		out = append(out, fmt.Sprintf("%d %s %s", u.Line, u.Code, u.Raw))
	}
	return out
}

func TestReadGodotScene(t *testing.T) {
	const head = "[gd_scene load_steps=2 format=3 uid=\"uid://self\"]\n"
	entry := func(attrs string) string { return head + "[ext_resource " + attrs + "]\n" }
	cases := []struct {
		name  string
		file  string
		body  string
		extra map[string]string
		want  []string
	}{
		{"path", "g/s/a.tscn", entry(`type="Script" uid="uid://a" path="res://a.gd" id="1_ab"`),
			map[string]string{"g/a.gd.uid": "uid://a\n"}, []string{"2 file g/a.gd"}},
		{"attribute order and godot 3 id", "g/s/a.tscn", entry(`id=1 path="res://a.gd" type="Script"`), nil, []string{"2 file g/a.gd"}},
		{"relative path", "g/s/a.tscn", entry(`path="../a.gd" id=1`), nil, []string{"2 file g/a.gd"}},
		{"sub-resource", "g/s/a.tscn", entry(`path="res://a.gd::2" id="1"`), nil, []string{"2 file g/a.gd"}},
		{"escaped quote", "g/s/a.tscn", entry(`type="a\"]b" path="res://a.gd" id="1"`), nil, []string{"2 file g/a.gd"}},
		{"nested project", "g/n/a.tscn", entry(`path="res://a.gd" id="1"`),
			map[string]string{"g/n/project.godot": "", "g/n/a.gd": ""}, []string{"2 file g/n/a.gd"}},
		{"inside a string", "g/a.tres", "[gd_resource format=3]\n; \" a comment\n[resource]\ntext = \"\\\"\n[ext_resource path=\\\"res://a.gd\\\" id=1]\n\"\n", nil, []string{}},
		{"missing", "g/s/a.tscn", entry(`path="res://no.gd" id="1"`), nil, []string{"2 missing-config no.gd"}},
		{"wrong case", "g/s/a.tscn", entry(`path="res://A.gd" id="1"`), nil, []string{"2 missing-config A.gd"}},
		{"directory", "g/s/a.tscn", entry(`path="res://s" id="1"`), nil, []string{"2 missing-config s"}},
		{"uid only", "g/s/a.tscn", entry(`uid="uid://a" id="1"`), nil, []string{"2 unresolved-alias "}},
		{"outside", "g/s/a.tscn", entry(`path="res://../x.gd" id="1"`), map[string]string{"x.gd": ""}, []string{"2 unsupported-construct ***"}},
		{"user path", "g/s/a.tscn", entry(`path="user://a.gd" id="1"`), nil, []string{"2 unsupported-construct ***"}},
		{"no project", "o/a.tscn", entry(`path="res://a.gd" id="1"`), nil, []string{"2 missing-config a.gd"}},
		{"uid moved by uid file", "g/s/a.tscn", entry(`uid="uid://a" path="res://a.gd" id="1"`),
			map[string]string{"g/b.gd.uid": "uid://a\n"}, []string{"2 unresolved-alias a.gd"}},
		{"uid moved by scene header", "g/s/a.tscn", entry(`uid="uid://b" path="res://a.gd" id="1"`),
			map[string]string{"g/b.tscn": "[gd_scene format=3 uid=\"uid://b\"]\n"}, []string{"2 unresolved-alias a.gd"}},
		{"uid moved by import", "g/s/a.tscn", entry(`uid="uid://i" path="res://a.gd" id="1"`),
			map[string]string{"g/i.png.import": "[remap]\n\nuid=\"uid://i\"\n"}, []string{"2 unresolved-alias a.gd"}},
		{"uid of a nested project", "g/s/a.tscn", entry(`uid="uid://a" path="res://a.gd" id="1"`),
			map[string]string{"g/n/project.godot": "", "g/n/b.gd.uid": "uid://a\n"}, []string{"2 file g/a.gd"}},
		{"unclosed header", "g/s/a.tscn", head + "[ext_resource path=\"res://a.gd\"\n", nil, []string{"2 parse-error "}},
		{"unclosed string", "g/s/a.tscn", head + "x = \"\n", nil, []string{"0 parse-error "}},
		{"not a text resource", "g/s/a.tres", "version https://example.invalid/spec\n", nil, []string{"0 parse-error "}},
		{"binary scene", "g/s/a.scn", "RSRC", nil, []string{"0 unsupported-construct "}},
		{"binary resource", "g/s/a.res", "RSRC", nil, []string{"0 unsupported-construct "}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"g/project.godot": "", "g/a.gd": "", "g/s/keep": "", c.file: c.body}
			for p, body := range c.extra {
				files[p] = body
			}
			got := readGodotFixture(t, files, c.file)
			if got.Dialect != "godot" || !slices.Equal(godotSummary(got), c.want) {
				t.Fatalf("%s %q, want %q", got.Dialect, godotSummary(got), c.want)
			}
			if got.Complete != (len(got.Unknowns) == 0) {
				t.Fatalf("complete = %v", got.Complete)
			}
		})
	}
}

func TestReadGodotSceneIsMeasured(t *testing.T) {
	var r Reader
	for _, d := range r.Dialects() {
		if d.ID == "godot" && d.Measured && slices.Equal(d.Kinds, []Kind{KindImport}) {
			return
		}
	}
	t.Fatal("godot is not listed as measured")
}
