import re

with open("engines/correlation/internal/repository/execution_identity_test.go", "r") as f:
    content = f.read()

content = content.replace(
    "repo, _ := repository.SetupTestDB(t)\n\tdb := repo.DB()",
    "repo, _ := repository.SetupTestDB(t)\n\tif repo == nil {\n\t\treturn // Skip handles this\n\t}\n\tdb := repo.DB()"
)

with open("engines/correlation/internal/repository/execution_identity_test.go", "w") as f:
    f.write(content)
