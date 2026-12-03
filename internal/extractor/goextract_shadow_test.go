package extractor_test

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B1 (#362): a parameter or local variable that shares a name with a
// same-file func or method resolves to the local object, never to the
// package-level func, so it is no call or reference to that func.
const shadowFixture = `package p

func id() string { return "" }

func f(id string) string { return id }

func run(handle func()) { handle() }
func handle() {}

type T struct{}
func (T) name() {}
func g(name func()) { name() }

func h() string { id := "x"; return id }

func k() string { return id() }
`

func TestGoExtractor_LocalShadowsSameFileFunc(t *testing.T) {
	nodes, err := extractor.NewGoExtractor().Extract("svc", "p.go", []byte(shadowFixture))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	for fn, bad := range map[string]string{
		"f":   "svc::p.id",
		"run": "svc::p.handle",
		"g":   "svc::p.name",
		"h":   "svc::p.id",
	} {
		if calls := callsOf(t, nodes, fn); slices.Contains(calls, bad) {
			t.Errorf("%s.Calls = %v: records %q, but the identifier is a local", fn, calls, bad)
		}
	}
	// The unshadowed call still resolves to the same-file func.
	if calls := callsOf(t, nodes, "k"); !slices.Contains(calls, "svc::p.id") {
		t.Errorf("k.Calls = %v, want svc::p.id", calls)
	}
}
