import re

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "r") as f:
    content = f.read()

# Replace getDB2 with getDB in the entire file
content = content.replace("getDB2(", "getDB(")

# We also need to remove the getDB2 definition
getDB2_def = """func getDB2(t *testing.T) *sql.DB {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable"
	}
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("Failed to connect to DB: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Skipf("DB not available: %v", err)
		return nil
	}
	return db
}"""
content = content.replace(getDB2_def, "")

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "w") as f:
    f.write(content)
