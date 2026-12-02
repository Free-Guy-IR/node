package rest

import (
	"log"
	"net"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

func (s *Service) validateApiKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKeyHeader := r.Header.Get("x-api-key")
		if apiKeyHeader == "" {
			http.Error(w, "missing x-api-key header", http.StatusUnauthorized)
			return
		}

		// check API key
		apiKey := s.ApiKey()

		key, err := uuid.Parse(apiKeyHeader)
		switch {
		case err != nil:
			http.Error(w, "invalid api key format: must be a valid UUID", http.StatusUnprocessableEntity)
			return
		case apiKey == uuid.Nil:
			http.Error(w, "node api key is not configured", http.StatusUnauthorized)
			return
		case key != apiKey:
			http.Error(w, "api key mismatch", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func requestClientIP(r *http.Request) (string, bool) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", false
	}
	return ip, true
}

func (s *Service) validateCurrentClient(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, ok := requestClientIP(r)
		if !ok {
			http.Error(w, "unknown ip", http.StatusServiceUnavailable)
			return
		}
		if !s.IsCurrentClient(ip) {
			http.Error(w, "node is controlled by another client", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Service) checkBackendMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(s.AllBackends()) == 0 {
			http.Error(w, "backend not initialized", http.StatusInternalServerError)
			return
		}
		if !s.AnyBackendStarted() {
			http.Error(w, "core is not started yet", http.StatusServiceUnavailable)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func LogRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		log.Printf("[API] New request from %s, %s, %s\n", r.RemoteAddr, r.Method, r.URL.Path)

		next.ServeHTTP(ww, r)

		log.Printf("[API] %s, %s, %s, %d\n", r.RemoteAddr, r.Method, r.URL.Path, ww.Status())
	})
}

func (s *Service) trackRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip, ok := requestClientIP(r); !ok || !s.IsCurrentClient(ip) {
			next.ServeHTTP(w, r)
			return
		}
		s.NewRequest()
		defer s.NewRequest()
		if r.Method == http.MethodPut && r.URL.Path == userSpeedsPath {
			s.EndSpeedCapLease()
		}

		next.ServeHTTP(w, r)
	})
}
