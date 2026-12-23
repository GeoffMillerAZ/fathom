package fixture

import . "os"

type holder struct{ Getenv string }

func dot(h holder) {
	_ = Getenv("DOTTED")
	_ = h.Getenv
	_ = holder{Getenv: "x"}
	_ = Environ()
}

func dotShadow(Getenv func(string) string) { _ = Getenv("HIDDEN") }
