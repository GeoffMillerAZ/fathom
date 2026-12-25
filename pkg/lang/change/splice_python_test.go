package change_test

import (
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

const splicePyBase = `import os
from shop import base


@wraps
class Cart:
    """A cart."""

    size = 1

    def add(self, item):
        return item

    def drop(self, item):
        return None


def total(cart):
    return 0
`

func TestSplicePython(t *testing.T) {
	with := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(splicePyBase) }
	const tail = "\n\ndef count(cart):\n    return 1\n"
	for name, c := range map[string]struct {
		ours, theirs, reason, at string
		holds                    []string
	}{
		"two members":         {ours: with("return item", "return 2"), theirs: with("return None", "return 3"), holds: []string{"return 2", "return 3"}},
		"added function":      {ours: with("return 0", "return 9"), theirs: splicePyBase + tail, holds: []string{"return 9", "def count"}},
		"two imports":         {ours: with("import os\n", "import os\nimport re\n"), theirs: with("import os\n", "import os\nimport io\n"), holds: []string{"import os\nimport io\nimport re\nfrom"}},
		"a side's order":      {ours: with("import os\n", "import os\nimport re\n"), theirs: with("import os\n", "import os\nimport zz\nimport io\n"), holds: []string{"import os\nimport re\nimport zz\nimport io\nfrom"}},
		"one module":          {ours: with("import os\n", "import os\nfrom a import zz\n"), theirs: with("import os\n", "import os\nfrom a import b\n"), holds: []string{"import os\nfrom a import b\nfrom a import zz\nfrom shop"}},
		"two orders":          {ours: with("import os\n", "import os\nimport re\nimport io\n"), theirs: with("import os\n", "import os\nimport io\nimport re\n"), reason: change.SpliceGap},
		"gap":                 {ours: with("import os", "import os as a"), theirs: with("from shop import base", "from shop import other"), reason: change.SpliceGap},
		"class body gap":      {ours: with("size = 1", "size = 2"), theirs: with("size = 1", "size = 3"), reason: change.SpliceGap, at: "shop.py#shop.Cart"},
		"header and member":   {ours: with("class Cart:", "class Cart(dict):"), theirs: with("return None", "return 3"), reason: change.SpliceChangedTwice, at: "shop.py#shop.Cart"},
		"docstring":           {ours: with("A cart.", "One."), theirs: with("A cart.", "Two."), reason: change.SpliceGap, at: "shop.py#shop.Cart"},
		"one member":          {ours: with("return None", "return 2"), theirs: with("return None", "return 3"), reason: change.SpliceChangedTwice, at: "shop.py#shop.Cart.drop"},
		"renamed and removed": {ours: with("def total(cart):", "def amount(cart):"), theirs: with("\n\ndef total(cart):\n    return 0\n", ""), reason: change.SpliceRemovedChanged, at: "shop.py#shop.total"},
		"chained target":      {ours: with("import os\n", "import os\na = f = 1\n"), theirs: splicePyBase + "\n\ndef f():\n    pass\n", reason: change.SpliceBoundTwice, at: "shop.py#shop.f"},
		"tuple target":        {ours: with("import os\n", "import os\n(f, g) = x\n"), theirs: splicePyBase + "\n\ndef f():\n    pass\n", reason: change.SpliceBoundTwice, at: "shop.py#shop.f"},
		"loop target":         {ours: with("import os\n", "import os\nfor f in x:\n    pass\n"), theirs: splicePyBase + "\n\ndef f():\n    pass\n", reason: change.SpliceBoundTwice, at: "shop.py#shop.f"},
		"with target":         {ours: with("import os\n", "import os\nwith x as f:\n    pass\n"), theirs: splicePyBase + "\n\ndef f():\n    pass\n", reason: change.SpliceBoundTwice, at: "shop.py#shop.f"},
		"conditional def":     {ours: with("import os\n", "import os\nif x:\n    def f():\n        pass\n"), theirs: splicePyBase + "\n\ndef f():\n    pass\n", reason: change.SpliceBoundTwice, at: "shop.py#shop.f"},
		"walrus":              {ours: with("import os\n", "import os\nif (f := x):\n    pass\n"), theirs: splicePyBase + "\n\ndef f():\n    pass\n", reason: change.SpliceBoundTwice, at: "shop.py#shop.f"},
		"match":               {ours: with("import os\n", "import os\nmatch x:\n    case f:\n        pass\n"), theirs: splicePyBase + tail, reason: change.SpliceUnread},
		"one fallback":        {ours: with("import os\n", "import os\ntry:\n    import f\nexcept ImportError:\n    f = None\n"), theirs: splicePyBase + tail, holds: []string{"f = None", "def count"}},
		"name bound twice":    {ours: with("return 0", "return 9"), theirs: splicePyBase + "\n\ndef total():\n    pass\n", reason: change.SpliceBoundTwice, at: "shop.py#shop.total"},
		"import of one name":  {ours: with("import os\n", "import os\nimport re\n"), theirs: with("import os\n", "import os\nfrom a import re\n"), reason: change.SpliceBoundTwice, at: "shop.py#shop.re"},
		"exports":             {ours: splicePyBase + "\n__all__ = []\n", theirs: with("import os\n", "import os\n__all__ = [1]\n"), reason: change.SpliceGap, at: "shop.py#shop.__all__"},
		"removed and used":    {ours: with("\n\ndef total(cart):\n    return 0\n", ""), theirs: splicePyBase + "\n\ndef count(cart):\n    return total(cart)\n", reason: change.SpliceRemovedUsed, at: "shop.py#shop.total"},
		"signature":           {ours: with("def total(cart):", "def total(cart, n):"), theirs: splicePyBase + "\n\ndef count(cart):\n    return total(cart)\n", reason: change.SpliceSignature, at: "shop.py#shop.total"},
		"tabs":                {ours: with("return 0", "return 9"), theirs: splicePyBase + "\n\ndef count(cart):\n\treturn 1\n", reason: change.SpliceIndent},
		"broken side":         {ours: with("return 0", "return ("), theirs: splicePyBase + tail, reason: change.SpliceUnread},
	} {
		t.Run(name, func(t *testing.T) {
			got := spliceSides(t, "shop.py", [3][]byte{[]byte(splicePyBase), []byte(c.ours), []byte(c.theirs)})
			if got.Reason != c.reason || got.At != c.at {
				t.Fatalf("got %s %q at %q, want %q at %q\n%s", got.Status, got.Reason, got.At, c.reason, c.at, got.Merged)
			}
			for _, want := range c.holds {
				if !strings.Contains(string(got.Merged), want) {
					t.Errorf("no %q in\n%s", want, got.Merged)
				}
			}
		})
	}
}
