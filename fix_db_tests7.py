with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "r") as f:
    content = f.read()

content = content.replace(r"\'", "'")

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "w") as f:
    f.write(content)

with open("engines/correlation/pkg/approvals/service_test.go", "r") as f:
    content = f.read()

content = content.replace(r"\'", "'")

with open("engines/correlation/pkg/approvals/service_test.go", "w") as f:
    f.write(content)

