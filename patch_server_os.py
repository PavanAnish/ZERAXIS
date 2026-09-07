import re

with open("engines/correlation/internal/api/server.go", "r") as f:
    content = f.read()

if '"os"' not in content:
    content = content.replace('import (', 'import (\n\t"os"', 1)

with open("engines/correlation/internal/api/server.go", "w") as f:
    f.write(content)
