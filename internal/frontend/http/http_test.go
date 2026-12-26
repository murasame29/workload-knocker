package httpserver

import (
	"net/http"
	"testing"
)

func TestNew_SetsConnectionLimits(t *testing.T) {
	t.Parallel()

	h := http.NotFoundHandler()
	s := New(8080, h, h, h, h, h, h, h)
	srv := s.server
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 || srv.MaxHeaderBytes <= 0 {
		t.Errorf("server limits are not all set: %+v", srv)
	}
}
