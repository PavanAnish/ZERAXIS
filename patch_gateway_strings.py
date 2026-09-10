with open("services/gateway/main.go", "r") as f:
    content = f.read()

content = content.replace('\t"strings"\n', '')

with open("services/gateway/main.go", "w") as f:
    f.write(content)
