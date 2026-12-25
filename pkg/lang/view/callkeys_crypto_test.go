package view

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestClassifyCryptoArgument(t *testing.T) {
	algorithms := []string{"md5", "sha256"}
	str := func(v string) callArg { return callArg{literal: true, value: v} }
	num := func(v string) callArg { return callArg{number: v} }
	for _, c := range []struct {
		name  string
		form  string
		arg   callArg
		found bool
		want  string
	}{
		{"listed", "algorithm", str("sha256"), true, "literal sha256 0"},
		{"listed in capitals prints the list spelling", "algorithm", str("SHA256"), true, "literal sha256 0"},
		{"unlisted", "algorithm", str("hunter2"), true, "withheld  0"},
		{"other spelling", "algorithm", str("sha-256"), true, "withheld  0"},
		{"number as algorithm", "algorithm", num("7"), true, "withheld  0"},
		{"other constant", "algorithm", callArg{constant: true}, true, "withheld  0"},
		{"expression", "algorithm", callArg{}, true, "computed  0"},
		{"absent", "algorithm", callArg{}, false, "unresolved  0"},
		{"size", "size", num("2048"), true, "literal rsa 2048"},
		{"hex size", "size", num("0x1_000"), true, "literal rsa 4096"},
		{"too large for a key", "size", num("1234567890"), true, "withheld rsa 0"},
		{"zero", "size", num("0"), true, "withheld rsa 0"},
		{"string as size", "size", str("2048"), true, "withheld rsa 0"},
		{"computed size", "size", callArg{}, true, "computed rsa 0"},
		{"absent size", "size", callArg{}, false, "unresolved rsa 0"},
	} {
		row := callRow{Form: c.form}
		if c.form == "size" {
			row.Algorithm = "rsa"
		}
		class, algorithm, size := classifyCryptoArgument(c.arg, c.found, row, algorithms)
		if got := fmt.Sprintf("%s %s %d", class, algorithm, size); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// cryptoRecord is one site as the native record writes it.
type cryptoRecord struct {
	Path      string `json:"path"`
	Row       string `json:"row"`
	Start     int    `json:"start"`
	End       int    `json:"end"`
	Class     string `json:"class"`
	Algorithm string `json:"algorithm,omitempty"`
	KeySize   int    `json:"key_size,omitempty"`
}

// The record is written by the go/types and scip-python oracles of lp2-54f over testdata/crypto.
func TestCryptoCallsAgreeWithNativeRecord(t *testing.T) {
	data, err := os.ReadFile("testdata/crypto-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []cryptoRecord
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	fixtures, err := fs.Sub(os.DirFS("testdata"), "crypto")
	if err != nil {
		t.Fatal(err)
	}
	result, err := ReadCallKeys(context.Background(), fixtures, "crypto", TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Skipped) != 0 {
		t.Fatalf("skipped %+v", result.Skipped)
	}
	var got []cryptoRecord
	for _, s := range result.Sites {
		if s.Key != "" {
			t.Errorf("a crypto site has a key: %+v", s)
		}
		got = append(got, cryptoRecord{s.Path, s.Row, s.Range.StartByte, s.Range.EndByte, s.Class, s.Algorithm, s.KeySize})
	}
	if len(want) < 30 || !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	for _, pkg := range []string{"crypto/md5", "crypto/rsa", "hashlib", "hmac", "ssl"} {
		if !slices.Contains(result.Packages, pkg) {
			t.Errorf("packages lack %s", pkg)
		}
	}
}

func TestReadCallKeysCryptoUnproven(t *testing.T) {
	got, err := ReadCallKeys(context.Background(), fstest.MapFS{
		"a.go": {Data: []byte("package p\nfunc f() { md5.New() }\n")},
		"b.py": {Data: []byte("hashlib.md5()\nimport ssl\nx: ssl.SSLContext\n")},
	}, "crypto", TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, s := range got.Sites {
		seen = append(seen, strings.TrimSpace(s.Path+" "+s.Class+" "+s.Algorithm))
	}
	if want := []string{"a.go unresolved", "b.py unresolved"}; !slices.Equal(seen, want) {
		t.Fatalf("got %q", seen)
	}
}
