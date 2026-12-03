package extractor

import "testing"

// B24: Compose resolves a services-level merge key before schema load, so
// "<<" is never a service; the reader discloses the merged configuration.
func TestComposeServicesMergeKeyIsNotAService(t *testing.T) {
	x := loadDockerComposeExtractor(t)
	src := "x-svcs: &svcs\n  web:\n    image: nginx:1.27\nservices:\n  <<: *svcs\n"
	door := &ComposeDocExtractor{DocExtractor: x}
	res, err := door.ExtractDoorDoc("svc", "compose.yaml", []byte(src))
	if err != nil {
		t.Fatalf("ExtractDoc: %v", err)
	}
	for _, s := range res.Nodes {
		if s.Name == "<<" {
			t.Errorf("merge key emitted as a symbol: %+v", s)
		}
	}
	merged := false
	for _, u := range res.Unresolved {
		merged = merged || u.Reason == "merged-configuration"
	}
	if !merged {
		t.Errorf("no merged-configuration unknown: %+v", res.Unresolved)
	}
}
