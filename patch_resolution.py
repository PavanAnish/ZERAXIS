import re

with open("engines/correlation/internal/repository/resolution.go", "r") as f:
    content = f.read()

# Modify the recStatus check
orig = '} else if recStatus != "APPROVED" {'
new_code = '} else if recStatus != "APPROVED" && recStatus != "MANUAL_INVESTIGATION_REQUIRED" {'

content = content.replace(orig, new_code)

with open("engines/correlation/internal/repository/resolution.go", "w") as f:
    f.write(content)

