package p

type T struct{ inner }

type inner struct{}

func (inner) M() {}
