# DeployPilot — Implementation Plan

## What We're Building

A DevOps command center where users manage services, trigger deployments, view logs, and get AI-powered failure analysis. Built with **Go + Next.js + PostgreSQL + MongoDB + Redis**.

---

## Architecture

```
                    ┌──────────────┐
                    │   Browser    │
                    └──────┬───────┘
                           │
                    ┌──────▼───────┐
                    │  Next.js     │  :3000
                    │  Frontend    │
                    └──────┬───────┘
                           │
                    ┌──────▼───────┐
                    │  Go API      │  :8080
                    │  Server      │
                    │  ┌─────────┐ │
                    │  │AI Worker│ │  (goroutine)
                    │  └─────────┘ │
                    └──┬───┬───┬───┘
                       │   │   │
              ┌────────┘   │   └────────┐
              ▼            ▼            ▼
         PostgreSQL    MongoDB       Redis
         :5432         :27017        :6379
         (Users,       (Deploy       (Cache,
          Services,     Logs,         Sessions)
          Deploys)      AI Analysis)

    ┌──────────────┐
    │  MCP Server  │  (separate Go binary, stdio)
    │  → calls Go  │
    │    API over   │
    │    HTTP       │
    └──────────────┘
```

---

## Project Structure

```
deploypilot/
├── PLAN.md
├── docker-compose.yml           # Local dev: Postgres, Mongo, Redis
├── Makefile                     # Common commands
│
├── backend/                     # Go API server
│   ├── cmd/
│   │   └── server/
│   │       └── main.go          # Entry point
│   ├── internal/
│   │   ├── config/              # Environment config
│   │   │   └── config.go
│   │   ├── middleware/           # Auth, RBAC, logging, CORS
│   │   │   ├── auth.go
│   │   │   ├── rbac.go
│   │   │   ├── logging.go
│   │   │   └── cors.go
│   │   ├── handler/             # HTTP handlers (controllers)
│   │   │   ├── auth.go
│   │   │   ├── service.go
│   │   │   ├── deploy.go
│   │   │   ├── dashboard.go
│   │   │   └── user.go
│   │   ├── model/               # Data models / structs
│   │   │   ├── user.go
│   │   │   ├── service.go
│   │   │   └── deployment.go
│   │   ├── repository/          # Database access layer
│   │   │   ├── postgres/
│   │   │   │   ├── user.go
│   │   │   │   ├── service.go
│   │   │   │   └── deployment.go
│   │   │   └── mongo/
│   │   │       ├── log.go
│   │   │       └── analysis.go
│   │   ├── service/             # Business logic layer
│   │   │   ├── auth.go
│   │   │   ├── service.go
│   │   │   ├── deploy.go
│   │   │   └── dashboard.go
│   │   ├── cache/               # Redis caching layer
│   │   │   └── cache.go
│   │   └── worker/              # AI background worker
│   │       └── analyzer.go
│   ├── migrations/              # PostgreSQL migrations
│   │   ├── 001_create_users.up.sql
│   │   ├── 001_create_users.down.sql
│   │   ├── 002_create_services.up.sql
│   │   ├── 002_create_services.down.sql
│   │   ├── 003_create_deployments.up.sql
│   │   └── 003_create_deployments.down.sql
│   ├── go.mod
│   └── go.sum
│
├── frontend/                    # Next.js app
│   ├── src/
│   │   ├── app/
│   │   │   ├── layout.tsx
│   │   │   ├── page.tsx              # Redirect to /dashboard
│   │   │   ├── login/page.tsx
│   │   │   ├── register/page.tsx
│   │   │   ├── dashboard/page.tsx
│   │   │   ├── services/
│   │   │   │   ├── page.tsx          # Service list
│   │   │   │   └── [id]/page.tsx     # Service detail + logs
│   │   │   └── settings/page.tsx     # Admin: user management
│   │   ├── components/
│   │   │   ├── Navbar.tsx
│   │   │   ├── ServiceCard.tsx
│   │   │   ├── DeployButton.tsx
│   │   │   ├── LogViewer.tsx
│   │   │   └── RoleGuard.tsx
│   │   ├── lib/
│   │   │   ├── api.ts               # API client (fetch wrapper)
│   │   │   └── auth.ts              # JWT token management
│   │   └── types/
│   │       └── index.ts             # TypeScript interfaces
│   ├── package.json
│   ├── next.config.js
│   └── tsconfig.json
│
├── mcp-server/                  # MCP server (Go binary)
│   ├── cmd/
│   │   └── mcp/
│   │       └── main.go
│   ├── internal/
│   │   ├── tools/
│   │   │   ├── list_services.go
│   │   │   ├── trigger_deploy.go
│   │   │   ├── get_logs.go
│   │   │   └── analyze_failure.go
│   │   └── client/
│   │       └── api.go               # HTTP client for Go API
│   ├── go.mod
│   └── go.sum
│
└── k8s/                         # Kubernetes manifests (Phase 4)
    ├── namespace.yaml
    ├── backend-deployment.yaml
    ├── frontend-deployment.yaml
    ├── postgres-statefulset.yaml
    ├── mongo-statefulset.yaml
    ├── redis-deployment.yaml
    ├── ingress.yaml
    └── configmap.yaml
```

---

## Phase 1: Core Backend (Days 1-4)

### Step 1.1 — Project Setup (Day 1 morning)

**What you do:**
- Initialize Go module: `go mod init github.com/yourusername/deploypilot`
- Set up `docker-compose.yml` with PostgreSQL, MongoDB, Redis
- Create `Makefile` with commands: `make run`, `make migrate`, `make test`
- Create config loader (reads from environment variables)
- Set up basic HTTP server with `chi` router (lightweight, idiomatic Go)

**Key files:**
- `backend/cmd/server/main.go` — wire everything together
- `backend/internal/config/config.go` — env-based config
- `docker-compose.yml` — databases
- `Makefile` — dev commands

**Go packages to install:**
```
go get github.com/go-chi/chi/v5          # Router
go get github.com/golang-jwt/jwt/v5      # JWT
go get github.com/lib/pq                 # PostgreSQL driver
go get go.mongodb.org/mongo-driver       # MongoDB driver
go get github.com/redis/go-redis/v9      # Redis client
go get golang.org/x/crypto               # Password hashing
go get github.com/golang-migrate/migrate # DB migrations
```

**What you learn:** Go project structure, dependency injection, config management

---

### Step 1.2 — Database Schema + Migrations (Day 1 afternoon)

**PostgreSQL migrations:**

```sql
-- 001_create_users.up.sql
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(50) NOT NULL DEFAULT 'viewer',  -- admin, developer, viewer
    created_at    TIMESTAMP DEFAULT NOW(),
    updated_at    TIMESTAMP DEFAULT NOW()
);

-- 002_create_services.up.sql
CREATE TABLE services (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(255) NOT NULL,
    repo_url    VARCHAR(500),
    environment VARCHAR(50) NOT NULL DEFAULT 'staging',  -- staging, production
    status      VARCHAR(50) NOT NULL DEFAULT 'inactive', -- active, inactive, deploying, failed
    created_at  TIMESTAMP DEFAULT NOW(),
    updated_at  TIMESTAMP DEFAULT NOW()
);

-- 003_create_deployments.up.sql
CREATE TABLE deployments (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id    UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    triggered_by  UUID NOT NULL REFERENCES users(id),
    status        VARCHAR(50) NOT NULL DEFAULT 'pending', -- pending, running, success, failed, rolled_back
    version       VARCHAR(100),
    started_at    TIMESTAMP DEFAULT NOW(),
    finished_at   TIMESTAMP
);
CREATE INDEX idx_deployments_service ON deployments(service_id);
CREATE INDEX idx_deployments_status ON deployments(status);
```

**MongoDB collections (created on first insert):**
```
deploy_logs: {
    deployment_id: string,
    service_id: string,
    lines: [
        { timestamp: Date, level: "info"|"warn"|"error", message: string }
    ],
    created_at: Date
}

ai_analyses: {
    deployment_id: string,
    service_id: string,
    summary: string,
    root_cause: string,
    suggestions: [string],
    severity: "low"|"medium"|"high"|"critical",
    created_at: Date
}
```

**What you learn:** SQL DDL, migrations, indexing, choosing relational vs document store

---

### Step 1.3 — Auth System (Day 2)

**What you build:**
1. `POST /auth/register` — validate email/password, hash password with bcrypt, store in PostgreSQL, return JWT
2. `POST /auth/login` — verify credentials, return JWT (access token + refresh token)
3. `GET /auth/me` — return current user from JWT claims
4. Auth middleware — extract JWT from `Authorization: Bearer <token>`, validate, inject user into request context

**JWT Claims:**
```go
type Claims struct {
    UserID string `json:"user_id"`
    Email  string `json:"email"`
    Role   string `json:"role"`
    jwt.RegisteredClaims
}
```

**Token strategy:**
- Access token: 15-minute expiry, sent in Authorization header
- Refresh token: 7-day expiry, stored in Redis with key `refresh:{user_id}`

**What you learn:** JWT auth flow, password hashing, middleware pattern, token refresh

---

### Step 1.4 — RBAC Middleware (Day 2)

**What you build:**
```go
// Usage in routes:
r.With(RequireRole("admin")).Get("/users", handler.ListUsers)
r.With(RequireRole("admin", "developer")).Post("/services/{id}/deploy", handler.TriggerDeploy)
r.With(RequireRole("admin", "developer", "viewer")).Get("/services", handler.ListServices)
```

**Permission matrix:**
| Endpoint                    | Admin | Developer | Viewer |
|-----------------------------|-------|-----------|--------|
| GET /services               | yes   | yes       | yes    |
| POST /services              | yes   | no        | no     |
| DELETE /services/:id        | yes   | no        | no     |
| POST /services/:id/deploy   | yes   | yes       | no     |
| GET /services/:id/logs      | yes   | yes       | yes    |
| GET /users                  | yes   | no        | no     |
| PUT /users/:id/role         | yes   | no        | no     |
| GET /dashboard/stats        | yes   | yes       | yes    |

**What you learn:** Role-based access control, middleware chaining, authorization vs authentication

---

### Step 1.5 — Service & Deployment CRUD (Day 3)

**What you build:**
- Repository layer: raw SQL queries for PostgreSQL (no ORM — you learn more this way)
- Service layer: business logic (validation, orchestration)
- Handler layer: HTTP request/response handling

**Architecture pattern (for every endpoint):**
```
Handler (parse request, validate input)
  → Service (business logic, rules)
    → Repository (database query)
      → Database
```

**Deploy simulation:**
- `POST /services/:id/deploy` creates a deployment record (status: "pending")
- A goroutine simulates the deploy: waits 5-10 seconds, randomly succeeds (80%) or fails (20%)
- During simulation, writes log lines to MongoDB every second
- Updates deployment status to "success" or "failed" when done

**What you learn:** Clean architecture layers, separation of concerns, goroutines, simulating async work

---

### Step 1.6 — Redis Caching (Day 4)

**What you cache:**
```go
// Dashboard stats — expensive aggregation query, cache for 60s
func (c *Cache) GetDashboardStats(ctx context.Context) (*Stats, error) {
    // Try cache first
    cached, err := c.redis.Get(ctx, "dashboard:stats").Result()
    if err == nil {
        var stats Stats
        json.Unmarshal([]byte(cached), &stats)
        return &stats, nil
    }
    // Cache miss — query DB
    stats := c.computeStats(ctx)
    // Store in cache with TTL
    data, _ := json.Marshal(stats)
    c.redis.Set(ctx, "dashboard:stats", data, 60*time.Second)
    return stats, nil
}
```

**Cache invalidation:**
- When a deployment finishes → delete `dashboard:stats` key
- When a service is created/deleted → delete `dashboard:stats` key
- Service status → cache per service with 30s TTL

**What you learn:** Cache-aside pattern, TTL strategy, cache invalidation, when to cache vs not

---

## Phase 2: Frontend (Days 5-8)

### Step 2.1 — Next.js Setup (Day 5)

**What you do:**
- `npx create-next-app@latest frontend --typescript --tailwind --app`
- Create API client wrapper (`lib/api.ts`) that auto-attaches JWT to requests
- Create auth context for login state
- Set up Tailwind for styling (keep it simple)

**API client pattern:**
```typescript
// lib/api.ts
const API_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

async function fetchAPI(path: string, options: RequestInit = {}) {
    const token = localStorage.getItem("token");
    const res = await fetch(`${API_URL}${path}`, {
        ...options,
        headers: {
            "Content-Type": "application/json",
            ...(token && { Authorization: `Bearer ${token}` }),
            ...options.headers,
        },
    });
    if (res.status === 401) {
        // Token expired — redirect to login
        window.location.href = "/login";
    }
    return res.json();
}
```

---

### Step 2.2 — Pages (Days 5-8)

Build in this order:

1. **Login + Register pages** (Day 5)
   - Form → call API → store JWT → redirect to dashboard

2. **Dashboard page** (Day 6)
   - Fetch `GET /dashboard/stats`
   - Show: total services, active deployments, recent failures
   - Simple cards with numbers

3. **Services list page** (Day 6)
   - Fetch `GET /services`
   - Table: name, environment, status, last deployed
   - "Create Service" button (admin only)

4. **Service detail page** (Day 7)
   - Fetch `GET /services/:id`
   - Deploy button → `POST /services/:id/deploy`
   - Deployment history table
   - Log viewer: fetch `GET /services/:id/logs`, display log lines

5. **Settings page** (Day 8)
   - Admin only (use `RoleGuard` component)
   - List users, change roles via dropdown
   - Fetch `GET /users`, `PUT /users/:id/role`

**RoleGuard component:**
```tsx
function RoleGuard({ allowedRoles, children }) {
    const { user } = useAuth();
    if (!allowedRoles.includes(user.role)) {
        return <p>You don't have access to this page.</p>;
    }
    return children;
}
```

**What you learn:** Next.js App Router, JWT client-side management, conditional rendering by role, API integration

---

## Phase 3: AI Worker + MCP Server (Days 9-12)

### Step 3.1 — AI Worker (Days 9-10)

**What you build:**
A background goroutine in the Go API server that:
1. Every 30 seconds, queries MongoDB for deployments with status "failed" that haven't been analyzed
2. Pulls the log lines for that deployment
3. Sends them to an LLM API (Claude or OpenAI) with a prompt like:
   ```
   Analyze this deployment failure. Provide:
   1. A one-sentence summary
   2. The likely root cause
   3. 2-3 suggestions to fix it
   4. Severity: low/medium/high/critical

   Logs:
   {log lines here}
   ```
4. Stores the LLM response in MongoDB `ai_analyses` collection
5. The frontend can then show the analysis on the service detail page

**What you learn:** Background workers, LLM API integration, structured output parsing, polling patterns

---

### Step 3.2 — MCP Server (Days 11-12)

**What you build:**
A separate Go binary that implements the MCP (Model Context Protocol) spec over stdio.

**4 Tools:**

| Tool | Description | Maps to API |
|------|-------------|-------------|
| `list_services` | List all services and their status | `GET /services` |
| `trigger_deploy` | Deploy a service by ID | `POST /services/:id/deploy` |
| `get_logs` | Get recent logs for a service | `GET /services/:id/logs` |
| `analyze_failure` | Get AI analysis of last failure | Reads from MongoDB `ai_analyses` |

**How it works:**
```
Claude (or any MCP client)
    │
    │ stdio (JSON-RPC)
    ▼
MCP Server binary
    │
    │ HTTP requests
    ▼
Go API Server (:8080)
    │
    ▼
Databases
```

The MCP server is a thin translation layer: it receives MCP tool calls over stdio, makes HTTP requests to your Go API, and returns the results.

**Configuration (claude_desktop_config.json):**
```json
{
    "mcpServers": {
        "deploypilot": {
            "command": "/path/to/deploypilot-mcp",
            "env": {
                "DEPLOYPILOT_API_URL": "http://localhost:8080",
                "DEPLOYPILOT_API_TOKEN": "your-jwt-token"
            }
        }
    }
}
```

**What you learn:** MCP protocol, JSON-RPC, building CLI tools in Go, API client patterns

---

## Phase 4: Docker + Kubernetes (Days 13-16)

### Step 4.1 — Dockerize Everything (Day 13)

**Dockerfiles:**
- `backend/Dockerfile` — multi-stage build (build Go binary, copy to alpine)
- `frontend/Dockerfile` — multi-stage build (npm build, serve with Node)
- `mcp-server/Dockerfile` — multi-stage Go build

**docker-compose.prod.yml** — runs everything together for testing before K8s

---

### Step 4.2 — Kind Cluster + K8s Manifests (Days 14-15)

**What you create:**
```bash
kind create cluster --name deploypilot
```

**K8s manifests:**
- `namespace.yaml` — deploypilot namespace
- `configmap.yaml` — environment variables
- `secret.yaml` — database passwords, JWT secret
- `postgres-statefulset.yaml` — PostgreSQL with persistent volume
- `mongo-statefulset.yaml` — MongoDB with persistent volume
- `redis-deployment.yaml` — Redis (no persistence needed for cache)
- `backend-deployment.yaml` — Go API (2 replicas)
- `frontend-deployment.yaml` — Next.js (2 replicas)
- Service resources for each deployment

**What you learn:** K8s primitives (Pod, Deployment, StatefulSet, Service, ConfigMap, Secret), persistent volumes

---

### Step 4.3 — Ingress NGINX (Day 16)

**Install:**
```bash
kubectl apply -f https://raw.githubusercontent.com/kubernetes/ingress-nginx/main/deploy/static/provider/kind/deploy.yaml
```

**Ingress config:**
```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
    name: deploypilot-ingress
    annotations:
        nginx.ingress.kubernetes.io/rewrite-target: /
spec:
    ingressClassName: nginx
    rules:
        - host: deploypilot.local
          http:
            paths:
                - path: /api
                  pathType: Prefix
                  backend:
                      service:
                          name: backend-service
                          port:
                              number: 8080
                - path: /
                  pathType: Prefix
                  backend:
                      service:
                          name: frontend-service
                          port:
                              number: 3000
```

**What you learn:** Ingress routing, path-based routing, TLS termination, NGINX annotations

---

## Phase 5 (Future): Free Cloud Deployment

**When ready to share with users:**
- Frontend → Vercel (connect GitHub repo, auto-deploys)
- Go API → Render or Fly.io (Dockerfile deploy)
- PostgreSQL → Neon (free tier)
- MongoDB → Atlas (free M0 cluster)
- Redis → Upstash (serverless, free tier)
- MCP server → distributed as a binary (users download and run locally)

---

## Phase 6 (Future): Multi-Tenancy

- Add `tenant_id` to all PostgreSQL tables
- Enable Row-Level Security
- Tenant middleware in Go
- Scoped Redis cache keys
- Scoped MongoDB queries
- Tenant-aware AI worker
- MCP server tenant auth

---

## SDE Best Practices Checklist (Apply Throughout)

- [ ] **Clean architecture**: handler → service → repository layers
- [ ] **Environment config**: never hardcode secrets, use env vars
- [ ] **Error handling**: consistent error response format, proper HTTP status codes
- [ ] **Input validation**: validate all request bodies before processing
- [ ] **Logging**: structured JSON logs with request IDs
- [ ] **Testing**: unit tests for service layer, integration tests for handlers
- [ ] **Git**: meaningful commits, feature branches, .gitignore for secrets
- [ ] **API design**: consistent naming, proper REST verbs, pagination on list endpoints
- [ ] **Security**: bcrypt passwords, JWT expiry, CORS config, rate limiting
- [ ] **Documentation**: API docs via Swagger/OpenAPI annotations

---

## Quick Reference: Commands You'll Use

```bash
# Local development
docker-compose up -d               # Start databases
make run                            # Start Go API server
cd frontend && npm run dev          # Start Next.js

# Database
make migrate-up                     # Run migrations
make migrate-down                   # Rollback last migration

# Kubernetes (Phase 4)
kind create cluster --name deploypilot
kubectl apply -f k8s/
kubectl get pods -n deploypilot
kubectl logs -f deployment/backend -n deploypilot

# MCP server
go build -o deploypilot-mcp ./mcp-server/cmd/mcp/
```
