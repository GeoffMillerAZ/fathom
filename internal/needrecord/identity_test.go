package needrecord

import (
	"encoding/json"
	"testing"
)

func TestPackageRecordIdentity(t *testing.T) {
	wire, err := json.Marshal(Record{
		SchemaVersion: Version, ProviderModule: "example.org/pkg", ToolchainVersion: "go1.24.0",
		GoEnv:      map[string]string{"GOVERSION": "go1.24.0", "GOARCH": "arm64", "GOOS": "linux", "GOFLAGS": "", "GOWORK": "off", "GOTOOLCHAIN": "local", "CGO_ENABLED": "0"},
		VendorMode: "strict", RootDigests: map[string]string{"consumer": Hash(nil)}, Modules: []byte("example.org/pkg\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	with := func(fields string) error {
		_, err := Decode(append([]byte("{"+fields), wire[1:]...))
		return err
	}
	for _, id := range []string{"", `"schema":"package-record",`, `"tier":"provisional",`, `"schema":"package-record","tier":"provisional",`} {
		if err := with(id); err != nil {
			t.Errorf("id %s: %v", id, err)
		}
	}
	for _, id := range []string{`"tier":null,`, `"schema":"",`, `"tier":"stable",`, `"schema":"deps",`, `"schema":"package-record","schema":"package-record",`, `"other":"unknown",`} {
		if err := with(id); err == nil {
			t.Errorf("accepted %s", id)
		}
	}
}
