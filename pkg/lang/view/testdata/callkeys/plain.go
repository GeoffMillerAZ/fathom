package fixture

import "os"

const name = "HOME"

func plain(key string, keys []string) {
	_ = os.Getenv("PATH")
	_ = os.Getenv(`RAW_KEY`)
	_ = os.Getenv(("PARENS"))
	_, _ = os.LookupEnv("SHELL")
	_ = os.Getenv(name)
	_ = os.Getenv(key)
	_ = os.Getenv("A" + "B")
	_ = os.Getenv(string("CONVERTED"))
	_ = os.Environ()
	_ = (os.Getenv)("WRAPPED")
	f := os.LookupEnv
	all := os.Environ
	_, _ = f, all
	for _, k := range keys {
		_ = os.Getenv(k)
	}
}

func shadowedLater() {
	_ = os.Getenv("BEFORE")
	os := fake{}
	_ = os.Getenv("LOCAL")
}

type fake struct{}

func (fake) Getenv(string) string { return "" }

func param(os fake) { _ = os.Getenv("PARAM") }
