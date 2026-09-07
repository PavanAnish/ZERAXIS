import re

with open("engines/correlation/internal/repository/execution_repo.go", "r") as f:
    content = f.read()

content = content.replace(
    "IncidentStatus        string",
    "IncidentStatus        string\n\tRecommendationStatus  string"
)

content = content.replace(
    "inc.status,",
    "inc.status,\n\t\tir.status,"
)

content = content.replace(
    "&rec.IncidentStatus,",
    "&rec.IncidentStatus,\n\t\t&rec.RecommendationStatus,"
)

with open("engines/correlation/internal/repository/execution_repo.go", "w") as f:
    f.write(content)

