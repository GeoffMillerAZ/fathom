package fixture

import "net/http"

type promoted struct{ *http.ServeMux }

func newMux() *http.ServeMux { return http.NewServeMux() }

func pair() (*http.ServeMux, error) { return nil, nil }

// Each is a mux to the type checker. The reader does not follow the form, so each stays unresolved.
func unproven(p promoted, muxes []*http.ServeMux, h http.Handler) {
	http.DefaultServeMux.Handle("/default", h)
	newMux().Handle("/result", h)
	mux, _ := pair()
	mux.Handle("/pair", h)
	p.Handle("/promoted", h)
	muxes[0].Handle("/index", h)
}
