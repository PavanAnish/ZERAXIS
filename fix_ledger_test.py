import re

with open("engines/correlation/internal/repository/ledger_security_test.go", "r") as f:
    content = f.read()

content = content.replace('"append-only"', '"prohibited"')

with open("engines/correlation/internal/repository/ledger_security_test.go", "w") as f:
    f.write(content)

