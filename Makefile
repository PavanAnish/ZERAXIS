.PHONY: up down build status test-health logs clean

up:
	docker compose -f infrastructure/docker/docker-compose.yml up -d --build

down:
	docker compose -f infrastructure/docker/docker-compose.yml down

build:
	docker compose -f infrastructure/docker/docker-compose.yml build

status:
	docker compose -f infrastructure/docker/docker-compose.yml ps

test-health:
	./scripts/test-health.sh

logs:
	docker compose -f infrastructure/docker/docker-compose.yml logs -f

clean:
	docker compose -f infrastructure/docker/docker-compose.yml down -v
