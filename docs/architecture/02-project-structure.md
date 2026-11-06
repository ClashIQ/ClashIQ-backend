# 02 — Project Structure

## Complete File Tree

```
c:\Users\chann\Projects\Exam-Arena\
│
├── Dockerfile                          ← Root Dockerfile (identical to deploy/Dockerfile)
├── docker-compose.yml                  ← Local dev: spins up PostgreSQL + Redis
├── .dockerignore
├── ExamArena_Insomnia_Collection.json  ← API test collection for Insomnia REST client
│
├── backend/                            ← Entire Go application lives here
│   ├── go.mod                          ← Go module definition + direct dependencies
│   ├── go.sum                          ← Locked dependency checksums
│   ├── .env                            ← Local environment variables (never commit!)
│   ├── .env.example                    ← Template showing all required env vars
│   │
│   ├── cmd/                            ← Runnable program entry points
│   │   ├── api/main.go                 ← ⭐ MAIN entry point — starts the HTTP server
│   │   ├── migrate/main.go             ← Database migration runner
│   │   ├── importer/main.go            ← Bulk question importer from JSON
│   │   └── testdb/main.go              ← Database connectivity test
│   │
│   ├── internal/                       ← Business logic (cannot be imported externally)
│   │   ├── config/
│   │   │   └── config.go               ← Reads all env vars into a Config struct
│   │   │
│   │   ├── auth/                       ← User registration, login, JWT token management
│   │   │   ├── dto.go                  ← Request/Response structs for auth endpoints
│   │   │   ├── handler.go              ← HTTP handlers (Register, Login, Refresh, Logout)
│   │   │   ├── service.go              ← Business logic (validation, hashing, JWT)
│   │   │   ├── repository.go           ← PostgreSQL queries (users, refresh_tokens tables)
│   │   │   └── auth_test.go            ← Unit tests
│   │   │
│   │   ├── user/                       ← User profile management
│   │   │   ├── dto.go
│   │   │   ├── handler.go              ← HTTP handlers (GetProfile, UpdateProfile, SwitchExam)
│   │   │   ├── service.go              ← Business logic (clears Redis queue on exam switch)
│   │   │   └── repository.go           ← PostgreSQL queries (users, user_xp, user_ratings)
│   │   │
│   │   ├── exam/                       ← Exam catalog management
│   │   │   ├── dto.go
│   │   │   ├── handler.go              ← HTTP handlers (ListExams, GetExam, CreateExam)
│   │   │   ├── service.go
│   │   │   ├── repository.go           ← PostgreSQL: exams, subjects, topics, exam_sections
│   │   │   └── exam_test.go
│   │   │
│   │   ├── question/                   ← Question bank management
│   │   │   ├── dto.go
│   │   │   ├── handler.go              ← HTTP handlers (Create, Get, List, BulkImport)
│   │   │   ├── service.go
│   │   │   ├── repository.go           ← Complex queries: random pick, bulk insert
│   │   │   └── question_test.go
│   │   │
│   │   ├── practice/                   ← Solo practice mode
│   │   │   ├── dto.go
│   │   │   ├── handler.go              ← HTTP handlers (Start, GetNext, Submit, Complete)
│   │   │   ├── service.go              ← In-memory session state tracker
│   │   │   └── repository.go           ← practice_sessions, practice_answers tables
│   │   │
│   │   ├── matchmaking/                ← Player queue management + friend challenges
│   │   │   ├── dto.go
│   │   │   ├── handler.go              ← HTTP handlers (JoinQueue, Cancel, Status, Challenge)
│   │   │   ├── service.go              ← Business logic for queue & challenges
│   │   │   ├── redis.go                ← Redis Sorted Set queue operations
│   │   │   └── matcher.go              ← Background goroutine: Elo-based matching loop
│   │   │
│   │   ├── battle/                     ← Live battle engine (the core of the app)
│   │   │   ├── dto.go
│   │   │   ├── handler.go              ← HTTP handlers (GetBattle, GetBattleHistory)
│   │   │   ├── service.go              ← Thin service layer wrapping repository
│   │   │   ├── engine.go               ← ⭐ AUTHORITATIVE BATTLE ENGINE (in-memory state machine)
│   │   │   ├── scoring.go              ← Elo rating + speed bonus calculations
│   │   │   ├── repository.go           ← PostgreSQL: battles, battle_questions, battle_answers
│   │   │   └── scoring_test.go
│   │   │
│   │   ├── leaderboard/                ← Rankings and analytics
│   │   │   ├── dto.go
│   │   │   ├── handler.go              ← HTTP handlers (Global, Exam, UserAnalytics, Topics)
│   │   │   ├── service.go
│   │   │   └── repository.go           ← Complex aggregate queries
│   │   │
│   │   ├── middleware/
│   │   │   ├── auth.go                 ← JWT Bearer token validation middleware
│   │   │   └── logging.go              ← HTTP request logger middleware
│   │   │
│   │   └── websocket/
│   │       ├── hub.go                  ← ⭐ WebSocket Hub: manages all connected clients
│   │       └── handler.go              ← WS upgrade + message dispatch (join_battle, submit_answer…)
│   │
│   ├── pkg/                            ← Shared, reusable packages
│   │   ├── database/
│   │   │   └── postgres.go             ← pgxpool connection pool factory
│   │   ├── hash/
│   │   │   ├── argon2.go               ← Argon2id password hashing/comparison
│   │   │   └── argon2_test.go
│   │   ├── jwt/
│   │   │   ├── jwt.go                  ← JWT Manager: generate + validate access tokens
│   │   │   └── jwt_test.go
│   │   ├── redis/
│   │   │   └── redis.go                ← Redis client factory (URL or host/port, TLS auto-detect)
│   │   └── response/
│   │       └── response.go             ← Standard JSON response envelope helpers
│   │
│   └── data/
│       └── sample_ssc_cgl_paper.json   ← Sample question data for bulk import testing
│
├── database/
│   └── migrations/
│       └── 001_initial_schema.sql      ← ⭐ COMPLETE PostgreSQL schema (25 tables + 8 enums)
│
└── deploy/
    ├── Dockerfile                      ← Multi-stage Docker build (builder + alpine runtime)
    └── cloudbuild.yaml                 ← Google Cloud Build CI/CD pipeline
```

---

## Architectural Pattern

This project follows the **Repository Pattern** layered into three tiers, per module:

```
Handler (HTTP Layer)
    ↓ calls
Service (Business Logic Layer)
    ↓ calls
Repository (Data Access Layer)
    ↓ queries
PostgreSQL / Redis
```

### What Each Layer Does

| Layer | File Name | Responsibility |
|---|---|---|
| **Handler** | `handler.go` | Decode HTTP request → call service → encode HTTP response |
| **Service** | `service.go` | Business rules, validation, orchestration between repos |
| **Repository** | `repository.go` | SQL queries against PostgreSQL; hides all DB details |
| **DTO** | `dto.go` | Data Transfer Objects — structs that cross layer boundaries |

### Why This Pattern?

- **Separation of concerns**: The handler doesn't know SQL; the repository doesn't know HTTP
- **Testability**: You can mock the repository and test service logic independently
- **Maintainability**: Changing the database only requires changing repository files

---

## Module Map

| Module | Purpose | Key File |
|---|---|---|
| `config` | Load all configuration | `config.go` |
| `auth` | Register, login, token lifecycle | `service.go` |
| `user` | Profile CRUD, exam switching | `service.go` |
| `exam` | Exam catalog | `repository.go` |
| `question` | Question bank + bulk import | `repository.go` |
| `practice` | Solo practice sessions | `service.go` (in-memory state) |
| `matchmaking` | Queue + friend challenges | `service.go` + `redis.go` + `matcher.go` |
| `battle` | Live battle state machine | `engine.go` ⭐ |
| `leaderboard` | Rankings + analytics | `repository.go` |
| `websocket` | Real-time event delivery | `hub.go` ⭐ |
| `middleware` | Auth + logging | `auth.go` |
| `pkg/jwt` | JWT creation + validation | `jwt.go` |
| `pkg/hash` | Argon2id password hashing | `argon2.go` |
| `pkg/database` | PostgreSQL pool factory | `postgres.go` |
| `pkg/redis` | Redis client factory | `redis.go` |
| `pkg/response` | JSON response formatting | `response.go` |

---

## Entry Point Bootstrap Order (`cmd/api/main.go`)

The `main()` function starts everything in this order:

```
1. Load Config (from .env / environment)
2. Connect to PostgreSQL (pgxpool)
3. Connect to Redis
4. Create JWT Manager
5. Create Auth Middleware
6. Create WebSocket Hub → start Hub goroutine
7. Create all Repositories
8. Create Battle Engine
9. Create Matchmaking Engine → start background ticker goroutine
10. Create all Services
11. Create all Handlers
12. Configure Chi Router + Middleware (Recoverer, Logger, CORS)
13. Register all HTTP routes
14. Start HTTP server on port 8080
15. Wait for SIGINT/SIGTERM → Graceful shutdown (10 second timeout)
```

> [!IMPORTANT]
> The server starts and serves HTTP routes even if PostgreSQL or Redis fails to connect. Handlers that require DB will simply be `nil` and their route groups won't be registered. This is a **resilience design**: the health check endpoint always works.

