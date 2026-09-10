import re

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "r") as f:
    content = f.read()

# remove func getDB(...) ... { ... }
# it goes from line 13 to line 27
content = re.sub(r'func getDB\(t \*testing\.T\) \*sql\.DB \{.*?return db\n\}\n', '', content, flags=re.DOTALL)

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "w") as f:
    f.write(content)
