package lang

import "testing"

func identityInput() ReaderIdentityInput {
	return ReaderIdentityInput{
		LibraryVersion: "v1.2.3",
		Matrix:         CapabilityMatrix{Dialects: []DialectCapabilities{{ID: "go"}}},
		CatalogDigest:  "sha256:aa",
		Options:        map[string]string{"values": "false"},
	}
}

func TestComputeReaderIdentity(t *testing.T) {
	base := ComputeReaderIdentity(identityInput())
	if base.Digest == "" || base.Unknown != "" || base != ComputeReaderIdentity(identityInput()) {
		t.Fatalf("identity is not stable: %+v", base)
	}
	cases := map[string]func(*ReaderIdentityInput){
		"library version":   func(in *ReaderIdentityInput) { in.LibraryVersion = "v1.2.4" },
		"capability matrix": func(in *ReaderIdentityInput) { in.Matrix.Dialects[0].ID = "c" },
		"catalog digest":    func(in *ReaderIdentityInput) { in.CatalogDigest = "sha256:bb" },
		"options":           func(in *ReaderIdentityInput) { in.Options["values"] = "true" },
	}
	for name, change := range cases {
		in := identityInput()
		change(&in)
		if got := ComputeReaderIdentity(in); got.Digest == base.Digest || got.Digest == "" {
			t.Errorf("%s: identity digest %q did not change from %q", name, got.Digest, base.Digest)
		}
	}
}

func TestComputeReaderIdentityUnknownComponent(t *testing.T) {
	for want, change := range map[string]func(*ReaderIdentityInput){
		"library-version-unknown": func(in *ReaderIdentityInput) { in.LibraryVersion = "" },
		"catalog-digest-unknown":  func(in *ReaderIdentityInput) { in.CatalogDigest = "" },
	} {
		in := identityInput()
		change(&in)
		if got := ComputeReaderIdentity(in); got.Digest != "" || got.Unknown != want {
			t.Errorf("%s: got %+v", want, got)
		}
	}
}
