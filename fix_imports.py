import re

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "r") as f:
    content = f.read()

content = content.replace('\t"os"\n', '')
content = content.replace('\t_ "github.com/lib/pq"\n', '')

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "w") as f:
    f.write(content)
