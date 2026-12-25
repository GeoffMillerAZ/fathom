package app

import (
	"strings"
	"example.com/m/lib"
	"example.com/m/named:other"
	"example.org/dep"
)

upper:    strings.ToUpper(lib.value)
named:    other.value
vendored: dep.value
