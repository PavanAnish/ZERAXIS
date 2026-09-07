import re

with open("engines/correlation/pkg/approvals/concurrency_test.go", "r") as f:
    content = f.read()

content = content.replace(
    "db := getDB(t)",
    "db := getDB(t)\n\tif db == nil {\n\t\treturn // DB not available\n\t}"
)

with open("engines/correlation/pkg/approvals/concurrency_test.go", "w") as f:
    f.write(content)
