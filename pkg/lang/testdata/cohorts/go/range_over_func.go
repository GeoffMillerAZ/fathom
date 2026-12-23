package p

func f(seq func(func(int) bool)) {
	for v := range seq {
		_ = v
	}
}
