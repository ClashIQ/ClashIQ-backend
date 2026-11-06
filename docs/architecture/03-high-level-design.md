# 03 — High-Level Design (HLD)

## System Architecture Overview

ExamArena is a **real-time competitive exam gaming backend**. It has two communication channels:

1. **REST API** — standard HTTP request/response (login, matchmaking, leaderboards)
2. **WebSocket** — persistent bidirectional connection for live battle events

---

## Architecture Diagram

```mermaid
flowchart TD
    subgraph Client["Client (Mobile / Web)"]
        A[React Native / Web App]
    end

    subgraph Network["Network Layer"]
        B[HTTPS / WSS]
    end

    subgraph CloudRun["Google Cloud Run — examarena-api container"]
        subgraph HTTP["HTTP Layer"]
            C[Chi Router]
            D[Recoverer Middleware]
            E[Logger Middleware]
            F[CORS Middleware]
            G[Auth JWT Middleware]
        end

        subgraph Handlers["Handler Layer"]
            H1[Auth Handler]
            H2[User Handler]
            H3[Exam Handler]
            H4[Question Handler]
            H5[Practice Handler]
            H6[Matchmaking Handler]
            H7[Battle Handler]
            H8[Leaderboard Handler]
            H9[WebSocket Handler]
        end

        subgraph Services["Service Layer"]
            S1[Auth Service]
            S2[User Service]
            S3[Exam Service]
            S4[Question Service]
            S5[Practice Service]
            S6[Matchmaking Service]
            S7[Battle Service]
            S8[Leaderboard Service]
        end

        subgraph BG["Background Workers"]
            BG1[WebSocket Hub goroutine]
            BG2[Matcher Engine ticker — 500ms]
        end

        subgraph Core["Core Engines"]
            CE1[Battle Engine — in-memory state machine]
            CE2[Redis Queue Manager]
        end

        subgraph Repos["Repository Layer"]
            R1[Auth Repo]
            R2[User Repo]
            R3[Exam Repo]
            R4[Question Repo]
            R5[Practice Repo]
            R6[Battle Repo]
            R7[Leaderboard Repo]
        end

        subgraph Pkg["Shared Packages"]
            P1[JWT Manager]
            P2[Argon2id Hasher]
            P3[Response Encoder]
        end
    end

    subgraph External["External Services"]
        DB[(PostgreSQL — Supabase)]
        RD[(Redis — Upstash)]
    end

    A -->|REST HTTP| B
    A -->|WebSocket ws://| B
    B --> C
    C --> D --> E --> F
    F --> G
    G --> H1 & H2 & H5 & H6 & H7 & H8 & H9
    F --> H3 & H4
    H1 --> S1 --> R1
    H2 --> S2 --> R2
    H3 --> S3 --> R3
    H4 --> S4 --> R4
    H5 --> S5 --> R5
    H6 --> S6 --> CE2
    H7 --> S7 --> R6
    H8 --> S8 --> R7
    H9 --> CE1
    S2 --> CE2
    CE1 --> R6 & R4
    CE1 --> BG1
    BG2 --> CE2
    BG2 --> CE1
    BG1 --> RD
    CE2 --> RD
    R1 & R2 & R3 & R4 & R5 & R6 & R7 --> DB
```

---

## How a REST Request Flows Through the System

Let's trace a **Login request** step by step:

```
POST /api/v1/auth/login
  │
  ▼
Chi Router                     → matches route to auth.Handler.Login
  │
  ▼
Recoverer Middleware           → catches any panic, returns 500
  │
  ▼
Logger Middleware              → records method, path, status, duration
  │
  ▼
CORS Middleware                → adds Access-Control headers
  │
  ▼  (no auth middleware for /auth routes)
  │
  ▼
auth.Handler.Login()           → decodes JSON body → LoginRequest struct
  │
  ▼
auth.authService.Login()       → validates email format, calls repo
  │
  ▼
auth.pgRepository.GetUserByEmail()  → SQL: SELECT FROM users WHERE email=$1
  │
  ▼  (got UserRecord with password_hash)
  │
  ▼
hash.ComparePasswordAndHash()  → Argon2id comparison (timing-safe)
  │
  ▼
jwt.Manager.GenerateAccessToken()  → creates signed HS256 JWT (15 min)
  │
  ▼
generateSecureRandomToken()    → 32-byte cryptographically random refresh token
  │
  ▼
auth.pgRepository.StoreRefreshToken()  → SHA-256 hash stored in refresh_tokens
  │
  ▼
response.JSON(w, 200, AuthResponse)   → {"success":true,"data":{user:{...},tokens:{...}}}
```

---

## How a WebSocket Battle Event Flows

```
Client connects:  GET /ws?token=<JWT>
  │
  ▼
websocket.Handler.ServeWS()
  → Validates JWT from query param
  → Upgrades HTTP → WebSocket
  → Creates Client{userID, send channel}
  → Registers in Hub
  → Starts readPump() + writePump() goroutines
  │
Client sends:  {"event_type":"join_battle","battle_id":"..."}
  │
  ▼
readPump() → Hub.JoinBattleRoom(userID, battleID)
  → Client is now subscribed to battle room
  │
Client sends:  {"event_type":"player_ready","battle_id":"..."}
  │
  ▼
readPump() → BattleEngine.MarkPlayerReady()
  → If both players ready → 3-second countdown → deliverNextQuestion()
  │
  ▼
BattleEngine.deliverNextQuestion()
  → Broadcasts "question_received" event to all clients in room
  │
Client sends:  {"event_type":"submit_answer","payload":{...}}
  │
  ▼
readPump() → BattleEngine.SubmitAnswer()
  → Records answer
  → If both answered → evaluateCurrentQuestion() (cancels timer)
  │
  ▼
BattleEngine.evaluateCurrentQuestion()
  → Scores both players
  → Persists answers to PostgreSQL (async goroutine)
  → Broadcasts "question_result"
  → 3-second delay → next question or completeBattle()
  │
  ▼
BattleEngine.completeBattle()
  → Calculates Elo changes
  → FinalizeBattle() in PostgreSQL (updates ratings, XP, win streaks)
  → Broadcasts "battle_completed"
```

---

## Component Responsibilities

### Chi Router
The HTTP multiplexer. Groups routes into `/api/v1/*`. Mounts sub-routers per module.
- **Think of it as:** a traffic cop that sends requests to the right handler

### Middleware Stack
Applied globally to every request in order:
1. `Recoverer` — catches panics so the server doesn't crash
2. `LoggerMiddleware` — logs every request
3. `CORS` — allows cross-origin requests (all origins in development)
4. `AuthMiddleware` — validates JWT, injects userID into context (only for protected routes)

### Battle Engine (`battle/engine.go`)
The most complex component. It is an **in-memory state machine** that manages every live battle.
- Lives as a singleton inside the main process
- Uses `sync.RWMutex` to protect concurrent access
- Stores all active battle rooms in a `map[uuid.UUID]*ActiveBattleRoom`
- **Does NOT use the database during the battle** — only at start (create) and end (finalize)
- Uses `time.AfterFunc` for server-side question timers

### WebSocket Hub (`websocket/hub.go`)
Manages all connected WebSocket clients.
- Uses channels (`register`, `unregister`, `broadcast`) for thread-safe communication
- Subscribes to Redis Pub/Sub so events can be relayed across multiple Cloud Run instances
- Each battle has its own "room" — only room members receive battle events

### Matchmaking Engine (`matchmaking/matcher.go`)
A background goroutine that runs every 500ms.
- Reads all candidates from Redis Sorted Sets
- Applies dynamic Elo tolerance (starts at 80, expands 15 pts/sec, caps at 400)
- Acquires distributed Redis locks before creating a match (prevents race conditions)
- Times out players after 60 seconds

### Redis Queue Manager (`matchmaking/redis.go`)
Abstracts all Redis operations for matchmaking:
- **Sorted Set**: queue ordered by enqueue timestamp
- **Hash**: per-user tracker (which queue, which exam, their rating)
- **SetNX**: distributed locking (atomic "set if not exists")
- **Hash (result)**: stores matched battle + opponent ID with 60-second TTL

---

## Why Redis Is Critical

Redis serves **three distinct roles** in this system:

| Role | Data Structure | TTL |
|---|---|---|
| Matchmaking queue | Sorted Set (score = enqueue timestamp) | 2 minutes |
| User queue tracker | Hash | 2 minutes |
| Distributed match lock | String (SetNX) | 5 seconds |
| Match result cache | Hash | 60 seconds |
| Battle reconnect tokens | String | 10 minutes |
| WebSocket Pub/Sub | Channel | N/A |

---

## Multi-Instance Consideration

Cloud Run can spin up multiple container instances. Each instance has its own Battle Engine (in-memory). The WebSocket Hub uses **Redis Pub/Sub** to relay battle events between instances:

```
Instance A: BattleEngine broadcasts "question_result"
  → Hub publishes to Redis channel "battle:events:{battleID}"
  → Instance B: Redis subscriber receives event
  → Hub dispatches to local clients on Instance B
```

> [!IMPORTANT]
> This means if two players are connected to different Cloud Run instances, they still receive the same battle events in real time via Redis Pub/Sub.

