package shadow

import p "example.test/lx70b-refused/provider/p"

var Used = p.X

func F() int {
	p := struct{ X int }{X: 2}
	return p.X
}
