with open("README.md", "r") as f:
    content = f.read()

content = content.replace("## Architecture Evolution (Phases 1 to 6)", "## Architecture Evolution (Phases 1 to 7)")

with open("README.md", "w") as f:
    f.write(content)
