with open("services/gateway/main.go", "r") as f:
    content = f.read()

content = content.replace(
    'mux.Handle(pathPrefix, http.StripPrefix(strings.TrimSuffix(pathPrefix, "/"), proxy)) // Note: might need to adjust strip prefix depending on the target routing',
    'mux.Handle(pathPrefix, proxy)'
)

with open("services/gateway/main.go", "w") as f:
    f.write(content)
