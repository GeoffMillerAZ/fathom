package lang_test

import (
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const phpFingerprintBase = `<?php
declare(strict_types=1);

namespace A\B;

use C\D;

/** doc */
class Box extends D
{
    private int $size = 1, $other = 2;
    const WIDE = 3;

    public function __construct(public readonly ?string $label = 'l') {}

    public function f(int $a): string
    {
        $x = <<<EOT
          one $a two
           {$a->p}
          EOT;
        $y = <<<'RAW'
        raw $a
        RAW;
        ?> <i><?= $a ?></i> <?php
        return (int) $a . "v {$x} w" . 'z'; // note
    }

    abstract function g(D $d);
}
`

func TestPHPFingerprintNeverEqualAcrossTokenChange(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) map[string]lang.Symbol {
		return pythonFingerprintSymbols(t, reader, "Box.php", src)
	}
	base := read(phpFingerprintBase)
	for _, name := range []string{"Box", "Box.f", "Box.g", "Box.$size", "Box.$other", "Box.WIDE", "Box.$label"} {
		s := base[name]
		if !strings.HasPrefix(s.SignatureFingerprint, "v1:sha256:") || !strings.HasPrefix(s.ContextFingerprint, "v1:sha256:") {
			t.Fatalf("%s: missing fingerprint: %+v", name, s)
		}
	}
	cases := []struct {
		name, of, old, new       string
		body, signature, context bool
	}{
		{"spaces", "Box.f", "return (int) $a", "return  (int) $a", false, false, false},
		{"comment", "Box.f", "// note", "# other", false, false, false},
		{"doc", "Box", "/** doc */", "/** @other */", false, false, false},
		{"string", "Box.f", `"v {$x} w"`, `"v {$x}  w"`, true, false, false},
		{"heredoc text", "Box.f", "two", "too", true, false, false},
		{"heredoc indent", "Box.f", "           {$a->p}", "            {$a->p}", true, false, false},
		{"heredoc interpolation", "Box.f", "{$a->p}", "{$a->q}", true, false, false},
		{"nowdoc", "Box.f", "raw $a", "raw  $a", true, false, false},
		{"inline html", "Box.f", "?> <i>", "?>  <i>", true, false, false},
		{"inline html end", "Box.f", "</i> <?php", "</i>  <?php", true, false, false},
		{"cast", "Box.f", "(int) $a", "(bool) $a", true, false, false},
		{"case", "Box.f", "return", "RETURN", true, false, false},
		{"spaced name", "Box.g", "g(D $d)", `g(\A \D $d)`, false, true, false},
		{"visibility", "Box.$size", "private int", "public int", false, true, false},
		{"first value", "Box.$other", "= 1,", "= 9,", false, false, false},
		{"own value", "Box.$other", "= 2;", "= 9;", true, false, false},
		{"constant", "Box.WIDE", "= 3", "= 4", true, false, false},
		{"promoted default", "Box.$label", "= 'l'", "= 'm'", true, false, true},
		{"namespace", "Box.f", `A\B;`, `A\C;`, false, false, true},
		{"use", "Box.f", `C\D;`, `C\E;`, false, false, true},
		{"strict", "Box.f", "strict_types=1", "strict_types=0", false, false, true},
		{"class header", "Box.f", "extends D", "extends E", false, false, true},
	}
	for _, tc := range cases {
		changed := strings.Replace(phpFingerprintBase, tc.old, tc.new, 1)
		if changed == phpFingerprintBase {
			t.Fatalf("%s: no edit", tc.name)
		}
		a, b := base[tc.of], read(changed)[tc.of]
		if b.SignatureFingerprint == "" {
			t.Errorf("%s: no value: %+v", tc.name, b)
			continue
		}
		if got := a.BodyFingerprint != b.BodyFingerprint; got != tc.body {
			t.Errorf("%s: body changed %v", tc.name, got)
		}
		if got := a.SignatureFingerprint != b.SignatureFingerprint; got != tc.signature {
			t.Errorf("%s: signature changed %v", tc.name, got)
		}
		if got := a.ContextFingerprint != b.ContextFingerprint; got != tc.context {
			t.Errorf("%s: context changed %v", tc.name, got)
		}
	}
}

func TestPHPFingerprintsWithheld(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for name, tc := range map[string]struct{ src, reason string }{
		"syntax error":   {"<?php\nfunction f() {}\n$x = = (;\n", "no-exact-node"},
		"no break space": {"<?php\nfunction f() { return\u00a0 1; }\n", ""},
	} {
		s := pythonFingerprintSymbols(t, reader, "c.php", tc.src)["f"]
		if tc.reason == "" && s.BodyFingerprint == "" {
			continue
		}
		if s.BodyFingerprint != "" || s.SignatureFingerprint != "" || s.ContextFingerprint != "" || s.FingerprintWithheld != tc.reason {
			t.Errorf("%s: want %q and no value: %+v", name, tc.reason, s)
		}
	}
}
