package observability

import (
	"net/http"
	"net/http/pprof"
)

var namedProfiles = [...]string{
	"goroutine",
	"heap",
	"allocs",
	"threadcreate",
	"block",
	"mutex",
}

// RegisterPProf installs the standard Go profiling handlers on FoodShop's
// explicit ServeMux. Importing net/http/pprof also initializes DefaultServeMux
// by standard-library design, but FoodShop never serves that global mux.
// These handlers have no business authentication because the loopback/private
// network boundary is their authority; public Caddy rejects /debug entirely.
func (*Handler) RegisterPProf(mux *http.ServeMux) {
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	for _, name := range namedProfiles {
		mux.Handle("GET /debug/pprof/"+name, pprof.Handler(name))
	}
}
