//go:build !linux

package web

import "net/http"

// SpendDeps is Linux-only: transcripts and quota history are read by the
// Linux server, so elsewhere the Spend & Pace routes are not registered.
type SpendDeps struct{}

func (s *Server) spendRoutes(*http.ServeMux) {}
