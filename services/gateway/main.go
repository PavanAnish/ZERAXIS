package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

const version = "0.1.0"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "healthy",
			"service": "gateway",
			"version": version,
		})
	})

	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"service": "gateway",
			"version": version,
		})
	})

	// Setup reverse proxies
	setupProxy(mux, "/api/auth/", "http://auth-service:8081")
	setupProxy(mux, "/api/products", "http://product-service:8082")
	setupProxy(mux, "/api/payments", "http://payment-service:8083")

	// Middleware for logging
	handler := logMiddleware(mux)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	slog.Info("Starting gateway service", "port", port, "version", version)
	if err := http.ListenAndServe(":"+port, handler); err != nil {
		slog.Error("Failed to start server", "error", err)
		os.Exit(1)
	}
}

func setupProxy(mux *http.ServeMux, pathPrefix, targetURL string) {
	target, err := url.Parse(targetURL)
	if err != nil {
		slog.Error("Invalid target URL", "url", targetURL, "error", err)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	
	mux.HandleFunc(pathPrefix, func(w http.ResponseWriter, r *http.Request) {
		// Strip /api prefix when forwarding to downstream services if needed, 
		// but for simplicity we'll just let downstream handle the full path or strip it here.
		// For now, let's forward as is, downstream will mount on /api/...
		proxy.ServeHTTP(w, r)
	})
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		// Create a custom ResponseWriter to capture status code
		rw := &responseWriter{w, http.StatusOK}
		next.ServeHTTP(rw, r)
		
		slog.Info("Request handled",
			"service", "gateway",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rw.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}
