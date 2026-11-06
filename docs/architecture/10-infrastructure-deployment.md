# 10 — Infrastructure & Deployment

## Local Development

### Prerequisites
- Docker Desktop (for local PostgreSQL + Redis)
- Go 1.25
- `.env` file with credentials

### Start Local Services
```bash
# Start PostgreSQL (port 5432) and Redis (port 6379)
docker-compose up -d

# Run database migrations
go run ./cmd/migrate

# Start the API server
go run ./cmd/api

# Optional: Import sample questions
go run ./cmd/importer
```

### docker-compose.yml
```yaml
services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: postgres
      POSTGRES_PASSWORD: postgrespassword
      POSTGRES_DB: examarena
    ports: ["5432:5432"]
    volumes: [pgdata:/var/lib/postgresql/data]

  redis:
    image: redis:7-alpine
    ports: ["6379:6379"]
    volumes: [redisdata:/data]
```

---

## Docker Image (Multi-Stage Build)

**File:** [`deploy/Dockerfile`](file:///c:/Users/chann/Projects/Exam-Arena/deploy/Dockerfile)

### Stage 1: Builder
```dockerfile
FROM golang:1.25-alpine AS builder
WORKDIR /app
RUN apk add --no-cache git ca-certificates tzdata
COPY backend/go.mod backend/go.sum ./
RUN go mod download                          # Cached layer — only re-runs if go.mod changes
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w -X main.version=1.0.0"  # Strip debug symbols → smaller binary
    -o /app/bin/examarena-api ./cmd/api
```

### Stage 2: Runtime (Alpine Linux ~20MB)
```dockerfile
FROM alpine:3.20
RUN addgroup -S appgroup && adduser -S appuser -G appgroup  # Non-root user
RUN apk --no-cache add ca-certificates tzdata
COPY --from=builder /app/bin/examarena-api /app/examarena-api
COPY database/ /app/database/               # Migrations available at runtime
USER appuser                                # Runs as unprivileged user
EXPOSE 8080
ENTRYPOINT ["/app/examarena-api"]
```

**Key design decisions:**
- `CGO_ENABLED=0` — statically linked binary, no C runtime dependency
- `-ldflags="-s -w"` — strips symbol table and debug info (reduces binary size ~30%)
- Multi-stage build — builder image is ~700MB, runtime image is ~20MB
- Non-root user — container security best practice

---

## Production Infrastructure

### Google Cloud Run

**File:** [`deploy/cloudbuild.yaml`](file:///c:/Users/chann/Projects/Exam-Arena/deploy/cloudbuild.yaml)

```yaml
# Cloud Run deployment config:
region: asia-south1       # Mumbai region (low latency for Indian users)
timeout: 3600             # 60-minute timeout (for persistent WebSocket sessions)
concurrency: 100          # Max 100 concurrent requests per instance
min-instances: 1          # Keep 1 always-warm instance (no cold starts for WS)
max-instances: 10         # Auto-scale up to 10 instances
memory: 1Gi              # 1GB RAM per instance
cpu: 1                   # 1 vCPU per instance
```

**Why Cloud Run for WebSockets?**
Cloud Run supports WebSockets with the `--timeout=3600` flag. The 60-minute timeout accommodates long battle sessions. Redis Pub/Sub bridges events between instances.

---

## CI/CD Pipeline (Google Cloud Build)

**Trigger:** Push to main branch (assumed — `cloudbuild.yaml` is the config)

```mermaid
flowchart LR
    A[git push to main] --> B[Cloud Build triggered]
    B --> C["Step 1: docker build\n-t asia-south1-docker.pkg.dev/{PROJECT}/examarena/api:{SHA}\n-f deploy/Dockerfile"]
    C --> D["Step 2: docker push --all-tags\nPushes :SHA and :latest tags"]
    D --> E["Step 3: gcloud run deploy\nexamarena-api\nwith new :SHA image"]
    E --> F[Zero-downtime deployment\nCloud Run manages traffic shift]
```

Each deployment uses the **commit SHA** as the image tag, ensuring exact traceability of which code is deployed. The `latest` tag also gets updated.

---

## External Services

### PostgreSQL — Supabase
- Managed PostgreSQL hosting
- Connection string: `DATABASE_URL=postgresql://postgres:...@db.pmvxytdkxforvfeuefve.supabase.co:5432/postgres`
- SSL enforced (Supabase always uses TLS)
- Connection pooler: pgbouncer is available via Supabase if needed

### Redis — Upstash
- Managed serverless Redis (HTTP + Redis protocol)
- Connection string: `REDIS_URL=rediss://...@neat-rat-153308.upstash.io:6379`
- TLS required (URL starts with `rediss://`)
- Auto-detected in `pkg/redis/redis.go`:
  ```go
  if strings.HasPrefix(cfg.URL, "rediss://") {
      opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
  }
  ```
- Upstash has a free tier — good for development/MVP

---

## Environment Variables Reference

| Variable | Default | Required | Purpose |
|---|---|---|---|
| `PORT` | 8080 | No | HTTP listen port |
| `ENV` | development | No | Environment label |
| `DATABASE_URL` | — | Yes (or individual vars) | Full PostgreSQL URL |
| `DB_HOST` | localhost | Fallback | PostgreSQL host |
| `DB_PORT` | 5432 | Fallback | PostgreSQL port |
| `DB_USER` | postgres | Fallback | DB username |
| `DB_PASSWORD` | postgres | Fallback | DB password |
| `DB_NAME` | examarena | Fallback | Database name |
| `DB_SSLMODE` | disable | No | SSL mode |
| `DB_MAX_CONNS` | 25 | No | Max pool connections |
| `DB_MIN_CONNS` | 5 | No | Min pool connections |
| `REDIS_URL` | — | Yes (or individual vars) | Full Redis URL |
| `REDIS_HOST` | localhost | Fallback | Redis host |
| `REDIS_PORT` | 6379 | Fallback | Redis port |
| `REDIS_PASSWORD` | — | Fallback | Redis password |
| `REDIS_DB` | 0 | No | Redis database number |
| `REDIS_TLS` | false | No | Force TLS for Redis |
| `JWT_SECRET` | (weak default) | **YES in production** | JWT signing key |
| `JWT_ISSUER` | examarena-api | No | JWT issuer claim |
| `JWT_ACCESS_EXPIRY_MINUTES` | 15 | No | Access token lifetime |
| `JWT_REFRESH_EXPIRY_DAYS` | 7 | No | Refresh token lifetime |

---

## Deployment Architecture Diagram

```mermaid
flowchart TD
    subgraph Client["Client Devices"]
        M[Mobile App]
        W[Web Browser]
    end

    subgraph GCP["Google Cloud Platform — asia-south1"]
        subgraph CB["Cloud Build"]
            B1[Build Docker image]
            B2[Push to Artifact Registry]
            B3[Deploy to Cloud Run]
        end

        subgraph AR["Artifact Registry"]
            IMG["examarena/api:SHA\nexamarena/api:latest"]
        end

        subgraph CR["Cloud Run — examarena-api"]
            I1["Instance 1\n1 vCPU / 1 GB RAM"]
            I2["Instance 2\n1 vCPU / 1 GB RAM"]
            I3["Instance N (auto-scale)"]
        end
    end

    subgraph External["External Managed Services"]
        SB[(Supabase\nPostgreSQL)]
        UP[(Upstash\nRedis)]
    end

    M & W -->|HTTPS + WSS| CR
    CR --> SB
    CR --> UP
    I1 & I2 & I3 -->|Redis Pub/Sub\nbattle events| UP
    B1 --> B2 --> AR --> B3 --> CR
```

---

## Logging

The application uses Go's standard `log` package (not structured logging):

```go
// In main.go and matcher.go:
log.Printf("✓ Connected to PostgreSQL successfully")
log.Printf("✓ Match created: Battle %s between %s (Elo %d) and %s (Elo %d)", ...)
```

The `LoggerMiddleware` logs every HTTP request:
```
[POST] /api/v1/auth/login 192.168.1.1:54321 - 200 (12.3ms)
```

Cloud Run captures all stdout/stderr logs and sends them to **Google Cloud Logging** automatically. No additional logging configuration is needed.

> [!NOTE]
> There is no structured logging (JSON format), no correlation IDs, and no distributed tracing. For production debugging at scale, switching to `zap` or `slog` with structured output would be recommended.

---

## Health Check

```
GET /health → 200 OK
{
    "status": "ok",
    "timestamp": "2026-11-05T14:30:00Z",
    "environment": "production",
    "database": true,
    "redis": true
}
```

Cloud Run can be configured to use this endpoint for liveness/readiness probes. Currently no probe is configured in `cloudbuild.yaml` — it uses the default port check.

---

## Server Timeouts

```go
srv := &http.Server{
    Addr:         ":8080",
    ReadTimeout:  60 * time.Second,     // Max time to read full request
    WriteTimeout: 5 * time.Minute,      // Max time to write response (long for WS)
    IdleTimeout:  5 * time.Minute,      // Keep-alive timeout
}
```

The 5-minute `WriteTimeout` accommodates long-running WebSocket sessions during battle sequences.

---

## Graceful Shutdown

```go
quit := make(chan os.Signal, 1)
signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
<-quit  // Block until signal received

shutdownCtx, _ := context.WithTimeout(context.Background(), 10*time.Second)
srv.Shutdown(shutdownCtx)  // 10 seconds to finish in-flight requests
```

When Cloud Run sends a SIGTERM (during deployment or scale-down), the server:
1. Stops accepting new connections
2. Waits up to 10 seconds for in-flight requests to complete
3. Closes PostgreSQL and Redis connections (via `defer` in main)
4. Exits cleanly

