import re

with open("engines/correlation/internal/api/server_test.go", "r") as f:
    content = f.read()

spoof_test = """
func TestAPI_SpoofedIdentityRejected(t *testing.T) {
	os.Setenv("API_INTERNAL_SECRET", "secret123")
	defer os.Unsetenv("API_INTERNAL_SECRET")

	db := getDB(t)
	defer db.Close()
	svc := approvals.NewService(db, nil)
	srv := api.New(nil, nil, svc, "8080")

	recID := setupRec(t, db, "PROPOSED")
	
	// Malicious container trying to spoof the header directly
	req := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/"+recID+"/approve", nil)
	req.Header.Set("X-Forwarded-User", "attacker")
	// Misses X-Internal-Secret

	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("Expected 403 Forbidden for untrusted caller, got %d", rr.Code)
	}
}
"""

if "TestAPI_SpoofedIdentityRejected" not in content:
    content += spoof_test

# Also update the other tests to include the secret since we enforce it now!
content = content.replace(
    'req.Header.Set("X-Forwarded-User", "admin@trusted.gateway")',
    'req.Header.Set("X-Forwarded-User", "admin@trusted.gateway")\n\treq.Header.Set("X-Internal-Secret", "") // empty env allows it, but let\'s just set it.'
)

with open("engines/correlation/internal/api/server_test.go", "w") as f:
    f.write(content)

