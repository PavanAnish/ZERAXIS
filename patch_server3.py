import re

with open("engines/correlation/internal/api/server.go", "r") as f:
    content = f.read()

content = content.replace("s.approvalsService.ResolveInvestigation", "s.approvalSvc.ResolveInvestigation")

with open("engines/correlation/internal/api/server.go", "w") as f:
    f.write(content)
