# ExamArena — Project Structure, Testing Strategy & Milestones

## 1. Project Directory Layout

The repository is structured as a clean Monorepo containing the Go backend, Expo mobile app, Vite admin portal, and database migrations.

```
Exam-Arena/
├── backend/                  # Go Modular Monolith
│   ├── cmd/
│   │   ├── api/              # REST & WebSocket Server
│   │   │   └── main.go
│   │   ├── admin/            # Admin Backoffice API
│   │   │   └── main.go
│   │   └── migrate/          # Migration CLI runner
│   │       └── main.go
│   ├── internal/             # Domain packages
│   │   ├── auth/             # Authentication & Token service
│   │   ├── user/             # User profiles & exam preference
│   │   ├── exam/             # Exam catalogs & sections
│   │   ├── question/         # Questions, options, translations
│   │   ├── matchmaking/      # Redis queues & Elo matcher
│   │   ├── battle/           # Authoritative duel state machine & scoring
│   │   ├── websocket/        # Hub, client lifecycle, event routers
│   │   ├── leaderboard/      # Redis ZSets & Postgres rankings
│   │   ├── analytics/        # Performance, weak topics, history
│   │   ├── practice/         # Solo mode logic
│   │   ├── challenge/        # Friend challenge invite codes
│   │   └── admin/            # CMS logic & bulk import
│   ├── pkg/                  # Shared utilities
│   │   ├── database/         # pgxpool connection & tx helper
│   │   ├── redis/            # Redis client & lock helpers
│   │   ├── jwt/              # RS256 token manager
│   │   ├── hash/             # Argon2id password hasher
│   │   ├── validator/        # Request payload validation
│   │   └── response/         # Standard JSON response envelope
│   ├── go.mod
│   └── go.sum
│
├── mobile/                   # Expo React Native App (TypeScript)
│   ├── app/                  # Expo Router filesystem routing
│   │   ├── (auth)/           # Login, Register screens
│   │   ├── (main)/
│   │   │   ├── (tabs)/       # Home, Practice, Leaderboard, Profile
│   │   │   ├── battle/       # Matchmaking radar, Duel screen, Result screen
│   │   │   └── exam-select.tsx
│   │   └── onboarding.tsx
│   ├── components/           # UI components (Atomic design)
│   ├── hooks/                # useBattle, useMatchmaking, useWebSocket
│   ├── stores/               # Zustand state stores (authStore, battleStore)
│   ├── services/             # Axios API client & WS client
│   └── package.json
│
├── admin/                    # Admin Dashboard (React + TypeScript + Tailwind)
│   ├── src/
│   │   ├── pages/            # Questions, Exams, Bulk Import, Analytics
│   │   └── components/
│   └── package.json
│
├── database/                 # Database migrations
│   └── migrations/
│       ├── 001_initial_schema.sql
│       └── ...
│
├── deploy/                   # GCP deployment manifests
│   ├── Dockerfile.api
│   ├── Dockerfile.ws
│   ├── cloudbuild.yaml
│   └── docker-compose.yml    # Local multi-container development
│
└── docs/                     # Architecture & Technical Specs
    └── architecture/
        ├── 01_requirements_and_high_level_design.md
        ├── 02_database_and_migrations.md
        ├── 03_rest_api_spec.md
        ├── 04_websocket_and_battle_engine.md
        ├── 05_matchmaking_system.md
        ├── 06_gcp_security_and_devops.md
        └── 07_project_structure_and_testing.md
```

---

## 2. Comprehensive Testing Strategy

### 1. Unit Testing
- **Go Business Logic**: Isolated tests for battle state machine, scoring formula, speed bonus decay, tie-breaker order, Elo recalculation, and JWT signing with mocked repositories.
- **Client Zod Schemas**: Validate registration, exam selection, and answer submission payloads.

### 2. Integration Testing (with Testcontainers-Go)
- **PostgreSQL Tests**: Spin up ephemeral PostgreSQL 16 container, apply `001_initial_schema.sql`, test complex queries (e.g. `exam_questions` many-to-many retrieval, cascade rules, transaction rollback on battle error).
- **Redis Tests**: Spin up ephemeral Redis container, execute matchmaking enqueue, concurrent locks, and pub/sub message deliveries.

### 3. Concurrency & Race Condition Tests
- **Double-Match Prevention**: 100 concurrent workers attempting to match the same pair of players in Redis. Verify that exactly 1 battle is created and 0 users get duplicated.
- **Double Answer Submission**: Simulate rapid duplicate HTTP/WS answer submissions for the same question. Verify only the first submission is evaluated (`uq_battle_answer`).

### 4. Load & Performance Testing (k6)
- **Matchmaking Throughput**: 1,000 virtual users joining exam queues simultaneously $\to$ target p95 $< 1\text{s}$.
- **WebSocket Answer Ingestion**: 500 active battles (1,000 concurrent sockets) submitting answers $\to$ target ack latency p95 $< 150\text{ms}$.

---

## 3. Implementation Plan & Milestones

| Milestone | Scope & Deliverables | Verification Criteria |
|---|---|---|
| **Phase 0** *(Current)* | Architecture, Technical Design, Schema DDL, Specs, User Approval | Complete documentation in `docs/` and architectural sign-off. |
| **Phase 1: Foundation** | Go project init, Postgres/Redis connection, Auth (Argon2id + RS256 JWT), User Profiles, Exam CRUD, Active Exam Selection & Switching API. | Integration tests passing for auth, exam switching, and queue cleanup. |
| **Phase 2: Question CMS** | Subjects, Topics, Question bank, Exam-Question mappings, Bulk CSV/Excel importer, Admin CRUD & validation. | Bulk import tests, question validation tests, draft $\to$ publish lifecycle. |
| **Phase 3: Solo Practice** | Solo practice engine, answer evaluation, step-by-step explanations, basic topic accuracy tracking. | Practice session API tests, accurate score computation. |
| **Phase 4: Matchmaking** | Redis sorted sets, exact same-exam matching, dynamic rating expansion, atomic locks, friend challenge links. | Concurrency tests ensuring 0 cross-exam matches and no duplicate matches. |
| **Phase 5: Real-Time Battle Engine** | WebSockets hub, Cloud Run Redis Pub/Sub coordination, authoritative timer & state machine, speed bonus scoring, reconnect tokens. | Simulated 2-player battle via WebSocket, disconnect/reconnect simulation. |
| **Phase 6: Gamification** | Exam-specific Elo rating calculations, XP ledger, Global & Exam Leaderboards in Redis + Postgres. | Rating calculation test suite, streak bonuses, leaderboard rank verification. |
| **Phase 7: Mobile App** | Expo React Native app: Auth, Onboarding, Exam Selector, Radar Matchmaking, Duel Arena, Result Breakdown, Practice, Profile. | End-to-end user journey in Expo simulator. |
| **Phase 8: Admin Dashboard** | React Vite dashboard: Exam manager, Question editor, Bulk uploader, Audit viewer. | Admin CRUD operations in browser. |
| **Phase 9: GCP Deploy & Scale** | Cloud Run, Cloud SQL, Memorystore Redis, Secret Manager, Cloud Build CI/CD, k6 load testing, Android Beta build. | Staging deployment live on GCP URL, load tests passing SLA. |

