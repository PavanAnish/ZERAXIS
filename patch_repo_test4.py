import re

with open("engines/correlation/internal/repository/execution_identity_test.go", "r") as f:
    content = f.read()

content = content.replace(
    "repo, _ := repository.SetupTestDB(t)\n\tif repo == nil {\n\t\treturn // Skip handles this\n\t}",
    "repo, err := repository.SetupTestDB(t)\n\tif err != nil {\n\t\tt.Skipf(\"DB not available: %v\", err)\n\t}"
)

with open("engines/correlation/internal/repository/execution_identity_test.go", "w") as f:
    f.write(content)
