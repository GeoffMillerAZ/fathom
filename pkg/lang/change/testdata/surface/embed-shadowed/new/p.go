package p

type T struct{ e }

type e struct{}

func (e) M(int) {}

func (T) M() {}
