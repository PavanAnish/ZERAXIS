# ZERAXIS Autonomous Cyber Defense Platform

A local security platform that continuously discovers infrastructure, evaluates risk, monitors behavior, and performs policy-controlled automated responses.

## Phase 1: Local Infrastructure Laboratory

This phase sets up the target infrastructure that the security platform will monitor and protect.

### Architecture

- **Gateway**: Routes external traffic to internal services
- **Auth Service**: Manages mock authentication
- **Product Service**: Example catalog service (connects to PostgreSQL)
- **Payment Service**: Example payment processing (connects to PostgreSQL)
- **PostgreSQL**: Shared database

### Running Locally

Prerequisites: Docker and Docker Compose

```bash
# Start all services
make up

# Check status
make status

# Test health
make test-health

# Stop everything
make down
```
