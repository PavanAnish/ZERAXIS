import re

with open("engines/correlation/internal/api/server.go", "r") as f:
    content = f.read()

# Add ServeHTTP
serve_http = """
// ServeHTTP makes the Server implement http.Handler, useful for testing.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}
"""
if "func (s *Server) ServeHTTP" not in content:
    content += serve_http

with open("engines/correlation/internal/api/server.go", "w") as f:
    f.write(content)
