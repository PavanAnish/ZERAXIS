import re

with open("services/gateway/main.go", "r") as f:
    content = f.read()

# Add Basic Auth and internal secret proxy for recommendations
setup_proxy = """
	setupProxy(mux, "/api/auth/", "http://auth-service:8081")
	setupProxy(mux, "/api/products/", "http://product-service:8082")
	setupProxy(mux, "/api/payments/", "http://payment-service:8083")

	// Phase 7.7: Trusted Authorization Gateway for Correlation API
	setupSecureProxy(mux, "/api/v1/recommendations/", "http://correlation-engine:8094")
"""

content = content.replace(
	'setupProxy(mux, "/api/auth/", "http://auth-service:8081")\n\tsetupProxy(mux, "/api/products/", "http://product-service:8082")\n\tsetupProxy(mux, "/api/payments/", "http://payment-service:8083")',
	setup_proxy
)

secure_proxy_func = """
func setupSecureProxy(mux *http.ServeMux, pathPrefix, targetURL string) {
	target, err := url.Parse(targetURL)
	if err != nil {
		slog.Error("Invalid target URL", "url", targetURL, "error", err)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	
	mux.HandleFunc(pathPrefix, func(w http.ResponseWriter, r *http.Request) {
		// 1. Authenticate human (Basic Auth for demonstration of proxy boundary)
		user, pass, ok := r.BasicAuth()
		if !ok || pass != "admin123" {
			w.Header().Set("WWW-Authenticate", `Basic realm="Restricted"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		
		// 2. Strip any client-supplied spoofed headers
		r.Header.Del("X-Forwarded-User")
		
		// 3. Inject authenticated identity and internal trust secret
		r.Header.Set("X-Forwarded-User", user)
		if secret := os.Getenv("API_INTERNAL_SECRET"); secret != "" {
			r.Header.Set("X-Internal-Secret", secret)
		}
		
		http.StripPrefix(pathPrefix, proxy).ServeHTTP(w, r)
	})
}
"""

if "setupSecureProxy" not in content:
    content += secure_proxy_func

with open("services/gateway/main.go", "w") as f:
    f.write(content)

