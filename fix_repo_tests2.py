with open("engines/correlation/internal/repository/execution_identity_test.go", "r") as f:
    content = f.read()

content = content.replace(r"\'", "'")

with open("engines/correlation/internal/repository/execution_identity_test.go", "w") as f:
    f.write(content)
