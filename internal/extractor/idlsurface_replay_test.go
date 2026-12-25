package extractor

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// The recorded answers in testdata/idlsurface are buf v1.76.0's descriptor of
// shop.proto and oasdiff v1.46.0's diffs of shop.yaml against an empty
// document and against its stub. The corpus grade is
// calibration/oracles/lang-library/lp2-41.

type idlKey struct{ kind, entity, field string }

type bufMessage struct {
	Name  string `json:"name"`
	Field []struct {
		Name  string `json:"name"`
		Label string `json:"label"`
	} `json:"field"`
	NestedType []bufMessage `json:"nestedType"`
	EnumType   []bufNamed   `json:"enumType"`
	Options    struct {
		MapEntry bool `json:"mapEntry"`
	} `json:"options"`
}

type bufNamed struct {
	Name   string     `json:"name"`
	Method []bufNamed `json:"method"`
}

func readRecorded(t *testing.T, name string, into any) {
	t.Helper()
	b, err := os.ReadFile("testdata/idlsurface/" + name)
	if err == nil {
		err = json.Unmarshal(b, into)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func bufListing(t *testing.T) map[idlKey]string {
	var file struct {
		MessageType []bufMessage `json:"messageType"`
		EnumType    []bufNamed   `json:"enumType"`
		Service     []bufNamed   `json:"service"`
	}
	readRecorded(t, "buf.json", &file)
	out := map[idlKey]string{}
	var message func(prefix string, m bufMessage)
	message = func(prefix string, m bufMessage) {
		if m.Options.MapEntry {
			return
		}
		name := prefix + m.Name
		out[idlKey{idlType, name, ""}] = "message"
		for _, f := range m.Field {
			presence := idlOptional
			if f.Label == "LABEL_REQUIRED" {
				presence = idlRequired
			}
			out[idlKey{"field", name, f.Name}] = presence
		}
		for _, n := range m.NestedType {
			message(name+".", n)
		}
		for _, e := range m.EnumType {
			out[idlKey{idlType, name + "." + e.Name, ""}] = "enum"
		}
	}
	for _, m := range file.MessageType {
		message("", m)
	}
	for _, e := range file.EnumType {
		out[idlKey{idlType, e.Name, ""}] = "enum"
	}
	for _, s := range file.Service {
		out[idlKey{idlType, s.Name, ""}] = "service"
		for _, r := range s.Method {
			out[idlKey{idlOperation, s.Name + "." + r.Name, ""}] = "declared"
		}
	}
	return out
}

type oasRoutes struct {
	Modified map[string]struct {
		Operations struct {
			Added []string `json:"added"`
		} `json:"operations"`
	} `json:"modified"`
}

func oasdiffListing(t *testing.T) map[idlKey]string {
	var added struct {
		Components struct {
			Schemas struct {
				Added []string `json:"added"`
			} `json:"schemas"`
		} `json:"components"`
	}
	var stubbed struct {
		Paths      oasRoutes `json:"paths"`
		Webhooks   oasRoutes `json:"webhooks"`
		Components struct {
			Schemas struct {
				Modified map[string]struct {
					Required, Properties struct {
						Added []string `json:"added"`
					}
				} `json:"modified"`
			} `json:"schemas"`
		} `json:"components"`
	}
	readRecorded(t, "oasdiff-empty.json", &added)
	readRecorded(t, "oasdiff-stub.json", &stubbed)
	out := map[idlKey]string{}
	for _, name := range added.Components.Schemas.Added {
		out[idlKey{idlType, name, ""}] = "schema"
	}
	for _, routes := range []oasRoutes{stubbed.Paths, stubbed.Webhooks} {
		for route, item := range routes.Modified {
			for _, method := range item.Operations.Added {
				out[idlKey{idlOperation, method + " " + route, ""}] = "declared"
			}
		}
	}
	for name, diff := range stubbed.Components.Schemas.Modified {
		for _, field := range diff.Properties.Added {
			presence := idlOptional
			if slices.Contains(diff.Required.Added, field) {
				presence = idlRequired
			}
			out[idlKey{"field", name, field}] = presence
		}
	}
	return out
}

func TestIDLSurfaceAgreesWithBufAndOasdiff(t *testing.T) {
	openapi, err := NewDocDialectExtractor("openapi")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		file    string
		extract func(string, string, []byte) (DocResult, error)
		native  map[idlKey]string
	}{
		{"shop.proto", NewProtoExtractor().ExtractDoorDoc, bufListing(t)},
		{"shop.yaml", openapi.ExtractDoc, oasdiffListing(t)},
	} {
		src, err := os.ReadFile("testdata/idlsurface/" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.extract("s", c.file, src)
		if err != nil || got.Incomplete != "" {
			t.Fatalf("%s: err %v incomplete %q", c.file, err, got.Incomplete)
		}
		unread := map[string]bool{}
		ours := map[idlKey]string{}
		for _, f := range got.Facts {
			switch {
			case f.Key == idlPackage, f.Key == idlImport:
				// buf's listing is of declarations.
			case f.Key == idlUnread:
				unread[f.Entity] = true
			case strings.HasPrefix(f.Key, idlFieldType):
				// buf's recording is graded by the LP2-183 corpus run.
			case strings.HasPrefix(f.Key, idlField):
				ours[idlKey{"field", f.Entity, strings.TrimPrefix(f.Key, idlField)}] = f.Value
			default:
				ours[idlKey{f.Key, f.Entity, ""}] = f.Value
			}
		}
		if len(c.native) == 0 {
			t.Fatalf("%s: empty native listing", c.file)
		}
		for k, v := range ours {
			if want, ok := c.native[k]; !ok || v != want && v != idlUnknown {
				t.Errorf("%s: %v is %q, native %q", c.file, k, v, want)
			}
		}
		for k := range c.native {
			if _, ok := ours[k]; !ok && !unread[k.entity] {
				t.Errorf("%s: %v is missing and not unread", c.file, k)
			}
		}
	}
}
