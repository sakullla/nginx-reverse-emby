---
description: Developer setup, build commands, test suites, Docker image builds, and control-plane verification for Nginx-Reverse-Emby.
---

# Development & Build

This page is for contributors building or testing Nginx-Reverse-Emby from source.

## Prerequisites

| Tool | Recommended Version |
| --- | --- |
| Go | 1.27.4+ |
| Node.js | 26 LTS |
| Docker | Recent Engine + Compose |

## Control Plane (Backend)

```bash
cd panel/backend-go
go run ./cmd/nre-control-plane
go test -short ./...
```

## Frontend

```bash
cd panel/frontend
npm ci
npm run dev     # Vite development server
npm test        # Vitest unit & behavior suite
npm run build   # Production bundle
```

With Vite running, use `npm run capture:ui` in another terminal under `panel/frontend`. Inspect both themes and responsive layouts. Label screenshots as sample data and remove real credentials. Verify the actual control plane and agents separately.

## Go Agent

```bash
cd go-agent
go run ./cmd/nre-agent
go test -short ./...
make build
```

Debug build with `pprof`:

```bash
go build -tags debug ./cmd/nre-agent
```

## Documentation Site

```bash
cd docs-site
npm ci
npm run dev
npm run build
```

## Docker Build

```bash
docker build -t nginx-reverse-emby .
docker compose up -d
```

The multi-stage `Dockerfile` builds the frontend, control plane, and cross-compiled `nre-agent` binaries (`linux`/`darwin`/`windows` for `amd64`/`arm64`).

## Control Plane Smoke Checks

After starting the container, verify core endpoints with `curl -H "X-Panel-Token: <token>"`:

| Endpoint | Expected |
| --- | --- |
| `/panel-api/health` | `200 OK` |
| `/panel-api/info` | `200 OK` |
| `/panel-api/agents` | `200 OK`, includes `local` (`is_local: true`) and `services_count` |
| `/panel-api/services` | `200 OK`, returns `services` array and `counts` |
| `/panel-api/public/join-agent.sh` | Downloadable public join script |
