import re

with open("infrastructure/docker/docker-compose.yml", "r") as f:
    content = f.read()

content = content.replace(
"""  correlation-engine:
    build:
      context: ../..
      dockerfile: engines/correlation/Dockerfile
    ports:
      - "8094:8094"
    networks:""",
"""  correlation-engine:
    build:
      context: ../..
      dockerfile: engines/correlation/Dockerfile
    networks:""")

with open("infrastructure/docker/docker-compose.yml", "w") as f:
    f.write(content)
