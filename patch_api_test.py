import re

with open("engines/correlation/internal/api/server_test.go", "r") as f:
    content = f.read()

content = content.replace('\n\t"context"', '')
content = content.replace('\n\t"strings"', '')

with open("engines/correlation/internal/api/server_test.go", "w") as f:
    f.write(content)
