package control

func Countdown() int {
	n := 5
	for range 5 {
		n--
	}
	return n
}
