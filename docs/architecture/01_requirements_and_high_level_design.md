# ExamArena — Requirements & High-Level Architecture

## 1. Product Requirement Summary

ExamArena is a mobile-first, real-time competitive exam gaming platform for Indian government exam aspirants (SSC, Railways, Banking, State PCS, etc.). Inspired by the mechanics of QuizUp/Matiks, it replaces dry mock tests with fast-paced, high-stakes 1v1 quiz battles.

### Core Product Loop
$$\text{Battle} \longrightarrow \text{Learn} \longrightarrow \text{Improve} \longrightarrow \text{Earn XP} \longrightarrow \text{Climb Rankings} \longrightarrow \text{Return}$$

### Essential Product Pillars
1. **Exam Selection & Switching Isolation**:
   - During onboarding, users select their primary competitive target (e.g., SSC CGL).
   - Only 1 active exam per user in MVP (database designed for $N$ exam targets).
   - Exam switching can happen at any time from Profile/Settings.
   - When switching exams:
     - The active exam preference is updated.
     - Any pending matchmaking queue entries for the old exam are invalidated and cleared immediately.
     - In-flight matchmaking requests are safely cancelled.
     - Future battles are strictly matched on the new exam.
     - **Historical Integrity**: Completed battles, scores, questions, and ratings earned under previous exams remain immutable and permanently tied to that historical exam.
2. **Normalized & Extensible Question Bank**:
   - `question_type` strictly describes format: `MCQ_SINGLE`, `MCQ_MULTIPLE`, `NUMERICAL`, `TRUE_FALSE`.
   - Exams are decoupled via a many-to-many junction (`exam_questions`), allowing a question to be shared across SSC CGL, SSC CHSL, and RRB NTPC with exam-specific marks and negative penalties.
   - Questions have localized content (`question_translations`), subject/topic taxonomy, and workflow states (`DRAFT`, `PUBLISHED`, `ARCHIVED`).
   - Answer keys are never leaked to clients before submission.
3. **Real-Time Matchmaking Isolation**:
   - **Hard Rule**: Users are strictly matched with opponents preparing for the exact same `exam_id`. An SSC CGL aspirant will never face an RRB NTPC aspirant.
   - Game mode, rating band (with wait-time expansion), and language are matched.
4. **Authoritative Server Engine**:
   - Clients only render UI and relay timestamped user inputs.
   - Server governs timers, questions, answer validity, speed bonuses, tie-breaking, disconnections, and ratings.
5. **Gamification & Analytics**:
   - Per-exam Elo ratings and global/exam-specific XP levels.
   - Post-battle deep dive: question-by-question review, step-by-step solutions, topic mastery, and weak-area diagnosis.

---

## 2. High-Level Architecture (C4 Context & Container)

The platform is designed as a **Modular Monolith** in Go, separating operational concerns while avoiding distributed microservices complexity.

```mermaid
flowchart TD
    subgraph Clients["Clients Layer"]
        Mobile["Expo React Native Mobile App\n(iOS / Android)"]
        AdminWeb["Admin Dashboard\n(React / TypeScript / Tailwind)"]
    end

    subgraph Ingress["Ingress & Edge Routing"]
        CloudLB["Google Cloud Load Balancer (HTTPS / WSS)"]
        CloudCDN["Cloud CDN / Cloud Storage (Static Assets & Question Media)"]
    end

    subgraph Compute["Application Layer (GCP Cloud Run)"]
        subgraph ModularMonolith["Go Modular Monolith Service"]
            AuthMod["Auth & User Domain"]
            ExamMod["Exam & Subject Domain"]
            QBankMod["Question Bank Domain"]
            MatchMod["Matchmaking Engine"]
            BattleMod["Battle Engine (Authoritative)"]
            WSMod["WebSocket Gateway & Hub"]
            SocialMod["Leaderboard & Analytics"]
            AdminMod["Admin CMS Domain"]
        end
    end

    subgraph Data["Persistence & In-Memory State Layer"]
        PG[("Google Cloud SQL\nPostgreSQL 16\n(Durable Source of Truth)")]
        Redis[("Google Cloud Memorystore\nRedis 7 (Valkey)\n(Match Queues, Pub/Sub, Cache)")]
        GCS[("Google Cloud Storage\n(Media & Bulk Uploads)")]
    end

    Mobile -->|REST API HTTPS| CloudLB
    Mobile -->|Real-Time Battles WSS| CloudLB
    AdminWeb -->|REST API HTTPS| CloudLB

    CloudLB --> CloudCDN
    CloudLB -->|HTTP/1.1 & HTTP/2 Cleartext| ModularMonolith

    ModularMonolith -->|VPC Peering / Private IP| PG
    ModularMonolith -->|VPC Peering / Private IP| Redis
    ModularMonolith -->|GCP IAM / Signed URLs| GCS
```

### Key Architectural Boundaries & Decisions

1. **Why Modular Monolith First?**
   - Single deployment unit, zero inter-service network overhead during latency-critical battle turns.
   - Shared domain models and transaction boundaries (e.g., atomic battle conclusion + rating write).
   - Domain directories (`internal/battle`, `internal/matchmaking`, `internal/question`) communicate via defined Go interfaces, ensuring clean extraction into standalone microservices if WebSocket concurrency demands it in the future.
2. **Stateless Cloud Run with Redis Pub/Sub**:
   - Cloud Run instances scale horizontally ($0 \to N$).
   - A player connected to Instance A can duel a player connected to Instance B because battle events are dispatched over Redis Pub/Sub channels keyed by `battle:{battle_id}`.
   - Ephemeral battle runtime state resides in Redis with write-behind or completion-flush to PostgreSQL.
3. **Database Separation of Concerns**:
   - **PostgreSQL**: Durable transactional record (users, exams, question bank, completed battles, rating ledgers, audit logs).
   - **Redis**: High-throughput ephemeral state (sorted-set matchmaking queues, distributed distributed mutexes via Redlock/SETNX, live WebSocket pub/sub, real-time leaderboard zsets).

---

## 3. Low-Level Design (Domain Boundaries & Interfaces)

The Go backend follows Clean Architecture principles within domain packages:

```mermaid
flowchart LR
    Handler["HTTP/WS Handlers\n(Transport Layer)"] --> Service["Service Layer\n(Business Logic / Rules)"]
    Service --> Repo["Repository Interfaces\n(Data Access Contract)"]
    Repo --> DBImpl["Postgres / Redis Implementation"]
```

### Core Domain Interfaces

```go
// Domain: Matchmaking
type Matchmaker interface {
    Enqueue(ctx context.Context, req EnqueueRequest) (*QueueTicket, error)
    Dequeue(ctx context.Context, userID uuid.UUID) error
    FindMatches(ctx context.Context, examID uuid.UUID, mode GameMode) ([]MatchResult, error)
}

// Domain: Battle Engine
type BattleEngine interface {
    CreateBattle(ctx context.Context, match MatchResult) (*Battle, error)
    ProcessAnswer(ctx context.Context, battleID, userID uuid.UUID, answer Submission) (*AnswerAck, error)
    HandleDisconnect(ctx context.Context, battleID, userID uuid.UUID) error
    HandleReconnect(ctx context.Context, battleID, userID uuid.UUID, reconnectToken string) (*BattleSnapshot, error)
    FinalizeBattle(ctx context.Context, battleID uuid.UUID) (*BattleResult, error)
}

// Domain: Question Bank
type QuestionRepository interface {
    FetchBattleQuestions(ctx context.Context, examID uuid.UUID, count int, difficulty string) ([]Question, error)
    GetPracticeQuestions(ctx context.Context, filter PracticeFilter) ([]Question, error)
}
```

