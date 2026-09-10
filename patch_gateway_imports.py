with open("services/gateway/main.go", "r") as f:
    content = f.read()
if '"strings"' not in content:
    content = content.replace('import (', 'import (\n\t"strings"', 1)
with open("services/gateway/main.go", "w") as f:
    f.write(content)
