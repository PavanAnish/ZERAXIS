# Phase 7.2: Dedicated Executor Engine

## Overview
The Executor Engine is a standalone, isolated microservice responsible for translating explicitly authorized, identity-validated intents into typed Docker API mutations. 

## Trust Boundary
- **NATS** is exclusively a transport medium. The `zeraxis.events.execution.authorized` event serves merely as a wake-up signal.
- **PostgreSQL** is the strict authorization authority.
- **Recommendation** provides the proposed action and the immutable target identity (`target_asset_id`, `target_container_id`, `target_image_digest`).
- **Human Approval** is required.
- **Executor** performs the final validation and applies the mutation.

## Allowlist
Only typed operations: `ContainerStop` and `NetworkDisconnect`.

## Isolation
The Executor is the ONLY ZERAXIS component with access to `/var/run/docker.sock`. All other engines (Discovery, Supply-Chain, Runtime, Detection, Correlation) operate entirely unprivileged without socket access.
