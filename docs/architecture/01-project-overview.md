# 01 — Project Overview

## What Is ExamArena?

**ExamArena** is a real-time competitive examination gaming platform built for Indian students preparing for major competitive exams (JEE, NEET, GATE, SSC CGL, etc.).

Instead of studying alone, two students can **battle each other live** — answering questions from their target exam simultaneously. The first to answer correctly with the fastest time wins more points. After every battle, an Elo-based rating system updates both players' ranks, just like a chess rating.

---

## The Core Idea in One Sentence

> **"Make exam preparation feel like a multiplayer game."**

---

## What Can a User Do?

| Feature | Description |
|---|---|
| **Register / Login** | Create an account with email and password |
| **Select Active Exam** | Pick which exam you're preparing for (JEE, NEET, etc.) |
| **Practice Mode** | Solo practice with questions from your selected exam |
| **Quick Duel (5 Qs)** | Join matchmaking and battle a similarly-rated opponent |
| **Classic Duel (10 Qs)** | Longer matchmaking battle with more questions |
| **Friend Challenge** | Generate a 6-character invite code, share with a friend, battle them directly |
| **Live Battle** | Real-time question delivery, answer submission via WebSocket |
| **Leaderboards** | Global XP leaderboard + per-exam Elo rating leaderboard |
| **Analytics** | View your win rate, accuracy, average response time, weak topics |

---

## Technology Stack

| Layer | Technology | Why |
|---|---|---|
| **Language** | Go (Golang) 1.25 | Fast, low memory, great for concurrent real-time systems |
| **HTTP Router** | Chi v5 | Lightweight, composable, idiomatic Go |
| **Database** | PostgreSQL (Supabase) | Relational, ACID-compliant, strong constraints |
| **DB Driver** | pgx v5 (pgxpool) | High-performance PostgreSQL driver with built-in connection pooling |
| **Cache / Queue** | Redis (Upstash) | Matchmaking queue, Pub/Sub for multi-instance WebSocket |
| **WebSockets** | gorilla/websocket | Real-time bidirectional communication for battles |
| **Auth** | JWT (HS256) + Argon2id | Stateless access tokens + secure password hashing |
| **Deployment** | Google Cloud Run | Serverless containers, auto-scaling, WebSocket support |
| **CI/CD** | Google Cloud Build | Automated build → push → deploy on git push |
| **Container** | Docker (multi-stage) | Small (~20MB) production image |

---

## Project at a Glance

```
ExamArena/
├── backend/                  ← All Go source code
│   ├── cmd/                  ← Entry points (runnable programs)
│   ├── internal/             ← Business logic (private packages)
│   └── pkg/                  ← Shared utilities (public packages)
├── database/migrations/      ← SQL schema files
├── deploy/                   ← Dockerfile + Cloud Build config
├── docs/architecture/        ← This documentation
└── docker-compose.yml        ← Local dev environment
```

---

## Who Are the Users?

1. **Students** — Register, practice, battle opponents
2. **Admins** (schema-only, not yet implemented in API) — Manage questions, exams, audit actions

---

## Key Numbers (From Config & Schema)

| Parameter | Value |
|---|---|
| JWT Access Token Lifetime | 15 minutes |
| JWT Refresh Token Lifetime | 7 days |
| PostgreSQL Connection Pool | 5 min — 25 max connections |
| Redis Connection Pool | 10 min — 50 max connections |
| Matchmaking Poll Interval | every 500ms |
| Matchmaking Queue Timeout | 60 seconds |
| Initial Elo Rating | 1,200 |
| Elo K-Factor | 32 |
| XP for Win / Draw / Loss | 100 / 50 / 25 |
| Questions per Quick Duel | 5 |
| Questions per Classic Duel | 10 |
| Time per Question | 30 seconds |
| Max Speed Bonus per Question | 50 points |
| Base Score per Correct Answer | 100 points |
| Rating Floor | 100 (can never go below) |
| Friend Challenge Expiry | 15 minutes |

---

## Existing Documentation

The project already has 7 design documents in `docs/architecture/` written during planning:

| File | Contents |
|---|---|
| `01_requirements_and_high_level_design.md` | Original HLD |
| `02_database_and_migrations.md` | DB design rationale |
| `03_rest_api_spec.md` | Original API spec |
| `04_websocket_and_battle_engine.md` | WS protocol design |
| `05_matchmaking_system.md` | Matchmaking algorithm |
| `06_gcp_security_and_devops.md` | GCP deployment plan |
| `07_project_structure_and_testing.md` | Project structure plan |

> [!NOTE]
> The new documentation set (this series, `01-` through `13-`) is a **reverse-engineered ground truth** based on the actual implemented source code, not the planning documents. Where the two differ, the new series reflects what actually exists.

