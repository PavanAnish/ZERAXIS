import re

with open("engines/correlation/cmd/correlation/main.go", "r") as f:
    content = f.read()

# Add import
import_idx = content.find('"github.com/pavanvanish/zeraxis/engines/correlation/internal/api"')
content = content[:import_idx] + '"github.com/pavanvanish/zeraxis/engines/correlation/pkg/approvals"\n\t' + content[import_idx:]


api_new_idx = content.find("srv := api.New(repo, corr, apiPort)")
approvals_init = """
	// ---- Approvals Service ----
	approvalSvc := approvals.NewService(repo.DB(), nc)

	// ---- HTTP API ----
	srv := api.New(repo, corr, approvalSvc, apiPort)
"""
content = content.replace("	// ---- HTTP API ----\n	srv := api.New(repo, corr, apiPort)", approvals_init)

with open("engines/correlation/cmd/correlation/main.go", "w") as f:
    f.write(content)

