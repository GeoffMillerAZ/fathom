package extractor

import "testing"

// An image a merge key brings in is not read, so it is unknown, not absent.
func TestComposeMergedImageReadsUnknown(t *testing.T) {
	door := &ComposeDocExtractor{DocExtractor: loadDockerComposeExtractor(t)}
	for name, src := range map[string]string{
		"service":  "x-b: &b {image: nginx:1.25}\nservices:\n  a: {<<: *b}\n",
		"list":     "x-b: &b {image: nginx:1.25}\nx-c: &c {init: true}\nservices:\n  a: {<<: [*c, *b]}\n",
		"services": "x-s: &s\n  a: {image: nginx:1.25}\nservices:\n  <<: *s\n",
		"root":     "x-r: &r\n  services:\n    a: {image: nginx:1.25}\n<<: *r\n",
	} {
		res, err := door.ExtractDoorDoc("svc", "compose.yaml", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		pin := ""
		for _, f := range res.Facts {
			if f.Key == "image.pin_class" {
				pin += f.Value
			}
		}
		if pin != "unknown" {
			t.Errorf("%s: image pins %q, facts %+v", name, pin, res.Facts)
		}
	}
}

// A field the mapping writes itself is not inherited, even when it is empty, and an empty document has no image.
func TestComposeMergeKeepsOwnEmptyField(t *testing.T) {
	door := &ComposeDocExtractor{DocExtractor: loadDockerComposeExtractor(t)}
	for name, src := range map[string]string{
		"no value":  "services:\n",
		"no key":    "x-a: 1\n",
		"empty":     "",
		"own empty": "x-r: &r\n  services:\n    a: {image: nginx:1.25}\n<<: *r\nservices:\n",
	} {
		res, err := door.ExtractDoorDoc("svc", "compose.yaml", []byte(src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range res.Facts {
			if f.Key == "image.pin_class" {
				t.Errorf("%s: an image is listed: %+v", name, f)
			}
		}
	}
}
