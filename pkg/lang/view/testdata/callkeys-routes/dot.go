package fixture

import . "net/http"

func dotted(m *ServeMux, h Handler) {
	Handle("/dot", h)
	m.Handle("/dot/param", h)
	n := NewServeMux()
	n.Handle("/dot/local", h)
}
