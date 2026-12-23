package deps

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestReadLockfileLicences(t *testing.T) {
	src := []byte(`{"lockfileVersion": 3, "packages": {
	"": {"name": "root", "license": "mit"},
	"node_modules/a": {"license": "private-words"},
	"node_modules/b": {"license": "UNLICENSED"},
	"node_modules/c": {"license": "SEE LICENSE IN private-words"},
	"node_modules/d": {"licenses": ["private-words"]},
	"node_modules/e": {},
	"node_modules/f": {"resolved": "packages/f", "link": true},
	"node_modules/g": {"resolved": "packages/gone", "link": true},
	"packages/f": {"name": "f", "license": "ISC"}
	}}`)
	got := ReadLockfile(src)
	have := map[string]string{}
	for _, e := range got.Entries {
		have[e.Path] = fmt.Sprintf("%s/%s/%s", e.Licence, e.LicenceState, e.LicenceUnknown)
	}
	for path, want := range map[string]string{
		"": "MIT/listed/", "node_modules/a": "/custom/", "node_modules/b": "/legacy-form/",
		"node_modules/c": "/by-file/", "node_modules/d": "/legacy-form/", "node_modules/e": "/none-written/",
		"node_modules/f": "ISC/listed/", "node_modules/g": "/unknown/link-target-not-listed", "packages/f": "ISC/listed/",
	} {
		if have[path] != want {
			t.Errorf("%q: %s, want %s", path, have[path], want)
		}
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{string(raw), fmt.Sprintf("%+v", got)} {
		if strings.Contains(text, "private") {
			t.Errorf("withheld text left: %s", text)
		}
	}
	if cargo := ReadCargoLockfile([]byte("version = 4\n[[package]]\nname = \"a\"\nversion = \"1.0.0\"\n")); cargo.LicenceUnknown != "not-in-lockfile" {
		t.Errorf("Cargo.lock licence: %q", cargo.LicenceUnknown)
	}
}
