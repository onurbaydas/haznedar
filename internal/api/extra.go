package api

import "net/http"

// extraRoutes registers the endpoints of the modules that sit on top of pools and shares
// (snapshots, schedules, backups, alerts …); each module adds its routes in its own file
// through registerModule.
func (s *Server) extraRoutes(m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc) {
	for _, reg := range modules {
		reg(s, m, g)
	}
}

var modules []func(s *Server, m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc)

func registerModule(f func(s *Server, m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc)) {
	modules = append(modules, f)
}
