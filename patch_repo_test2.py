import re

with open("engines/correlation/internal/repository/execution_identity_test.go", "r") as f:
    content = f.read()

content = content.replace("db := getDB2(t)", "repo, _ := repository.SetupTestDB(t)\n\tdb := repo.DB()")
content = content.replace("repo := repository.NewForTest(db)", "")

with open("engines/correlation/internal/repository/execution_identity_test.go", "w") as f:
    f.write(content)
