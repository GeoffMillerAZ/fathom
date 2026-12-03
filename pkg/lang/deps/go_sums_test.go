package deps

import (
	"testing"

	"golang.org/x/mod/module"
)

func TestGoModulePayloadSums(t *testing.T) {
	const (
		importPath = "example.org/dependency"
		version    = "v1.2.3"
		hash       = "h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
		other      = "h1:AQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
		payload    = importPath + " " + version + " " + hash + "\n"
		metadata   = importPath + " " + version + "/go.mod " + other + "\n"
		historical = importPath + " " + version + " h1:G7mAYYxgmS0lVkHyy2hEOLQCFB0DlQFTMLWggykrydY=\n"
	)
	key := module.Version{Path: importPath, Version: version}
	for _, test := range []struct {
		name, sum string
		want      bool
	}{
		{"downloadable payload", payload, true},
		{"payload with metadata", metadata + payload, true},
		{"duplicate matching payload", payload + payload, true},
		{"metadata only", metadata, false},
		{"historical empty go.mod hash", historical, false},
		{"historical entry with payload", historical + payload, true},
		{"conflicting hashes", payload + importPath + " " + version + " " + other + "\n", false},
		{"conflicting metadata", payload + metadata + importPath + " " + version + "/go.mod " + hash + "\n", false},
		{"noncanonical version", payload + importPath + " v1 " + hash + "\n", false},
		{"invalid hash", importPath + " " + version + " h1:garbled\n", false},
		{"invalid data after payload", payload + "malformed\n", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, got := goModulePayloadSums([]byte(test.sum))[key]
			if got != test.want {
				t.Fatalf("payload pin present = %t, want %t", got, test.want)
			}
		})
	}
}
