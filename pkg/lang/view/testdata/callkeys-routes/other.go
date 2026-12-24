package fixture

import "net/http"

type router struct{ http.ServeMux }

func (router) Handle(string, http.Handler) {}

type registrar interface {
	Handle(string, http.Handler)
}

type maker struct{}

func (maker) NewServeMux() router { return router{} }

func others(r router, i registrar, h http.Handler) {
	r.Handle("/router", h)
	i.Handle("/interface", h)
	{
		http := maker{}
		http.NewServeMux().Handle("/shadowed", h)
		mux := http.NewServeMux()
		mux.Handle("/shadowed/local", h)
	}
	mux := http.NewServeMux()
	{
		mux := r
		mux.Handle("/hidden", h)
	}
	mux.Handle("/seen", h)
	for _, mux := range []router{r} {
		mux.Handle("/range", h)
	}
}
