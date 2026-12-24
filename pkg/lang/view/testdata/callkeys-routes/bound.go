package fixture

import web "net/http"

type server struct {
	mux   *web.ServeMux
	plain web.ServeMux
	inner struct{ mux *web.ServeMux }
	*web.ServeMux
}

type outer struct{ server *server }

var shared = web.NewServeMux()
var typed web.ServeMux

func bound(param *web.ServeMux, s *server, o outer, pattern string, h web.Handler, f web.HandlerFunc) {
	web.Handle("/package", h)
	web.HandleFunc("GET /package/{id}", f)
	param.Handle("/param", h)
	s.mux.HandleFunc("POST example.com/field/{rest...}", f)
	s.plain.Handle("/plain", h)
	s.inner.mux.Handle("/inner", h)
	s.ServeMux.Handle("/embedded", h)
	o.server.mux.Handle("/nested", h)
	shared.Handle("/shared", h)
	typed.HandleFunc("/typed", f)
	local := web.NewServeMux()
	(local).HandleFunc(pattern, f)
	local.HandleFunc("/a"+pattern, f)
	(*local).Handle((`/raw/{$}`), h)
	literal := &web.ServeMux{}
	literal.Handle("/literal", h)
	web.NewServeMux().Handle("/chained", h)
	copied := local
	copied.Handle("/copied", h)
	func() { local.Handle("/closure", h) }()
	register := local.HandleFunc
	register("/value", f)
}
