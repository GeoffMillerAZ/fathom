package extractor

import "testing"

func signaturesOf(t *testing.T, lang, path, src string) map[string]string {
	t.Helper()
	e, err := NewTSExtractor(lang)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	nodes, err := e.Extract("s", path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, n := range nodes {
		out[n.Name] = n.Signature
	}
	return out
}

func TestRubyLocalSingletonMethod(t *testing.T) {
	got := signaturesOf(t, "ruby", "a.rb", `class C
  def make(param)
    local = Object.new
    def local.one(a); end
    def param.two; end
    def @ivar.three; end
    def vcall.four; end
  end
  def self.five; end
end
top = 1
def top.six; end
def unbound.seven; end
`)
	for _, name := range []string{"local.one", "param.two", "@ivar.three", "C.five", "top.six", "vcall.four", "unbound.seven"} {
		if got[name] == "" {
			t.Errorf("%s has no signature: %v", name, got)
		}
	}
	for _, name := range []string{"four", "seven"} {
		if _, ok := got[name]; ok {
			t.Errorf("%s is defined", name)
		}
	}
}

func TestKotlinBodilessSignature(t *testing.T) {
	got := signaturesOf(t, "kotlin", "a.kt", `abstract class C {
    abstract fun one(
        a: Int,
        b: Int,
    ): Int // note

    @Suppress
    abstract fun two()

    external fun three(a: Int)
}
`)
	for name, want := range map[string]string{
		"C.one":   "abstract fun one( a: Int, b: Int, ): Int",
		"C.two":   "@Suppress abstract fun two()",
		"C.three": "external fun three(a: Int)",
	} {
		if got[name] != want {
			t.Errorf("%s = %q, want %q", name, got[name], want)
		}
	}
}

func TestKotlinObjectExpressionInInit(t *testing.T) {
	got := signaturesOf(t, "kotlin", "a.kt", `class C {
    init {
        fun local() = 1
        val o = object : Closeable {
            override val name = 1
            inner class Inner { fun deep() {} }
            override fun close() {}
        }
    }
}
`)
	if got["close"] != "override fun close()" {
		t.Errorf("close = %q in %v", got["close"], got)
	}
	for _, name := range []string{"name", "Inner", "Inner.deep"} {
		if _, ok := got[name]; !ok {
			t.Errorf("%s is not defined: %v", name, got)
		}
	}
	for _, name := range []string{"local", "C.local", "C.close", "C.name", "C.Inner", "C.o"} {
		if _, ok := got[name]; ok {
			t.Errorf("%s is defined", name)
		}
	}
}
