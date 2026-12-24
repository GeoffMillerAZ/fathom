package fixture

import (
	"flag"
	f "flag"
)

var name = flag.String("name", "", "")
var dry = (flag.String)("dry-run", "", "")
var aliased = f.String("log.level", "", "")
var value string

type set struct{}

func (set) String(string, string, string) {}

func register(key string, args []string) {
	flag.String(key, "", "")
	flag.String("has space", "", "")
	flag.String("a"+"b", "", "")
	flag.StringVar(&value, "addr", "", "")
	flag.StringVar(&value, key, "", "")
	flag.StringVar(&value, `raw`, "", "")
	fn := flag.String
	fn("indirect", "", "")
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	fs.String("not-the-package", "", "")
	flag.CommandLine.String("nor-this", "", "")
	var s set
	s.String("local", "", "")
}

func shadow(flag set) { flag.String("shadowed", "", "") }
