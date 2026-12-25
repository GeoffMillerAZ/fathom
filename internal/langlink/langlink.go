// Package langlink is the registry of optional extractor families for the
// language library (ADR-092). A family is a set of dialects whose extractors
// pull in a heavy dependency (the CUE family needs cuelang.org/go), so pkg/lang
// does not link them: a sibling package registers its family from init, and a
// Reader asks for it by name.
package langlink

import (
	"sort"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/langroute"
)

// CUE is the name of the CUE family.
const CUE = "cue"

// FamilyDialects names the dialects each family reads. It is static, so a
// Reader that did not link a family can still leave its dialects out of
// Dialects.
var FamilyDialects = map[string][]string{
	CUE: {"cue", "fathom-concerns", "fathom-layer-packs", "timoni"},
}

// Family is a registered family: the router options that add its extractors.
type Family struct {
	Name    string
	Options func() []langroute.Option
	// Occurrences reads one whole file of the family for the places that write
	// name, or gives the reason the file is not read.
	Occurrences func(path string, src []byte, name string) (Occurrences, string)
	// Embeds reads one whole file of the family for the files it embeds, or
	// gives the reason the file is not read.
	Embeds func(path string, src []byte) ([]Embed, string)
}

// Embed is one embed declaration. It names File or Glob as written, unless
// Unread says the reader does not know its form.
type Embed struct {
	Line               int
	File, Glob         string
	AllowEmpty, Unread bool
}

// Occurrences holds byte spans, start and exclusive end, of one file.
type Occurrences struct {
	Names    [][2]int
	Computed [][2]int // places that may read name and do not write it
	// Comments and Strings are the text of every comment and string, with
	// escapes decoded, for the caller to count in. It never leaves the library.
	Comments, Strings []string
}

var (
	mu       sync.RWMutex
	registry = map[string]Family{}
	defaults = map[string]bool{}
)

// Register makes f available to Lookup. A second registration of a name
// replaces the first.
func Register(f Family) {
	mu.Lock()
	defer mu.Unlock()
	registry[f.Name] = f
}

// LinkByDefault makes every Reader built after it link the family called name,
// as if each had asked for it. A program calls it from init.
func LinkByDefault(name string) {
	mu.Lock()
	defer mu.Unlock()
	defaults[name] = true
}

// Defaults is every family LinkByDefault named, sorted.
func Defaults() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(defaults))
	for n := range defaults {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Lookup is the registered family called name.
func Lookup(name string) (Family, bool) {
	mu.RLock()
	defer mu.RUnlock()
	f, ok := registry[name]
	return f, ok
}

// Names is every family FamilyDialects knows, sorted.
func Names() []string {
	out := make([]string, 0, len(FamilyDialects))
	for n := range FamilyDialects {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
