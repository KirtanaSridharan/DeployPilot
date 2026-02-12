# DeployPilot

A DevOps deployment dashboard for tracking services and deployments across environments. Built with Go (backend) and Next.js (frontend, coming soon).

## What it does

DeployPilot lets teams register microservices, trigger deployments, and monitor their status through a dashboard. Think of it as a simplified ArgoCD-style deployment tracker.

- **Service management** — Register services with name, repo URL, and environment
- **Deploy simulation** — Trigger deployments that simulate real container workflows (pull image, health check, etc.) with 80/20 success/failure ratio
- **Real-time logs** — Each deployment writes timestamped log lines to MongoDB
- **Dashboard stats** — Aggregated metrics (total services, deployments, success rate, recent deploys) cached in Redis
- **Role-based access** — Admin, Developer, and Viewer roles with permission-based route protection

## Tech Stack

| Layer | Technology |
|-------|-----------|
| API Server | Go + Chi router |
| Auth | JWT (access + refresh tokens) + bcrypt |
| Primary DB | PostgreSQL 16 (users, services, deployments) |
| Log Storage | MongoDB 7 (deploy logs) |
| Cache | Redis 7 (dashboard stats, refresh tokens) |
| Frontend | Next.js (coming soon) |

## Architecture

```
backend/
├── cmd/server/          # Entry point
├── internal/
│   ├── config/          # Environment-based configuration
│   ├── handler/         # HTTP handlers (request/response)
│   ├── middleware/       # Auth, RBAC, CORS
│   ├── model/           # Data structs
│   ├── repository/      # Database access
│   │   ├── postgres/    # PostgreSQL repos (users, services, deployments)
│   │   └── mongo/       # MongoDB repo (deploy logs)
│   ├── service/         # Business logic
│   └── cache/           # Redis cache-aside layer
└── migrations/          # SQL migration files
```

## Prerequisites

- [Go 1.21+](https://go.dev/dl/)
- [Docker](https://docs.docker.com/get-docker/) (for PostgreSQL, MongoDB, Redis)
- [golang-migrate](https://github.com/golang-migrate/migrate) (`brew install golang-migrate`)

## Getting Started

```bash
# 1. Start databases
make db-up

# 2. Run migrations
make migrate-up

# 3. Start the API server
make run
```

The server starts on `http://localhost:8080`.

## API Endpoints

### Public
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/auth/register` | Register a new user |
| POST | `/api/auth/login` | Login and get tokens |
| POST | `/api/auth/refresh` | Refresh access token |

### Protected (requires JWT)
| Method | Path | Role | Description |
|--------|------|------|-------------|
| GET | `/api/auth/me` | Any | Get current user |
| GET | `/api/services` | Any | List all services |
| GET | `/api/services/:id` | Any | Get a service |
| POST | `/api/services` | Admin | Create a service |
| DELETE | `/api/services/:id` | Admin | Delete a service |
| POST | `/api/services/:id/deploy` | Admin, Developer | Trigger a deployment |
| GET | `/api/services/:id/deployments` | Any | List deployments for a service |
| GET | `/api/deployments/:id/logs` | Any | Get deploy log lines |
| GET | `/api/dashboard/stats` | Any | Get dashboard statistics |

## Running Tests

```bash
# Requires databases running (make db-up)
make test
```

22 integration tests covering auth, RBAC, service CRUD, deployments, and dashboard stats.

## Makefile Commands

```bash
make help           # Show all commands
make run            # Run the API server
make build          # Build binary to bin/server
make test           # Run all tests
make db-up          # Start database containers
make db-down        # Stop database containers
make db-reset       # Stop containers and delete data
make migrate-up     # Run pending migrations
make migrate-down   # Rollback last migration
```
