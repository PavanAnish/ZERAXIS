# ZERAXIS Autonomous Cyber Defense Platform

A local security platform that continuously discovers infrastructure, evaluates risk, monitors behavior, and performs policy-controlled automated responses.

## Phase 1: Local Infrastructure Laboratory

This phase sets up the target infrastructure that the security platform will monitor and protect.

### Phase 2: Asset Discovery Engine

The discovery engine runs as a standalone service inside the Docker network. It polls the Docker API to detect containers, ports, and networks, generating discovery events and persisting an infrastructure inventory into PostgreSQL.

### Architecture

- **Discovery Engine**: Standalone Go service parsing `/var/run/docker.sock`.
- **Gateway**: Routes external traffic to internal services
- **Auth Service**: Manages mock authentication
- **Product Service**: Example catalog service
- **Payment Service**: Example payment processing
- **PostgreSQL**: Shared database

### Running Locally

Prerequisites: Docker and Docker Compose

```bash
# Start all services (Lab + Discovery Engine)
make up

# Check status
make status

# Test Phase 1 health
make test-health

# Test Phase 2 discovery 
make test-discovery

# Stop everything
make down
```
