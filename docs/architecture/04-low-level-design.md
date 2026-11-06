# 04 — Low-Level Design (LLD)

## Module-by-Module Internal Design

This document explains what happens *inside* each module — the actual functions, their inputs, outputs, and interactions.

---

## 1. `auth` Module

### Responsibility
Handles user registration, login, token refresh, and logout.

### Interface Chain

```
auth.Handler
  └── auth.Service (interface)
        └── auth.authService (concrete)
              └── auth.Repository (interface)
                    └── auth.pgRepository (concrete)
```

### Key Functions

#### `Register(ctx, RegisterRequest) → (*AuthResponse, error)`
1. Normalize email (trim + lowercase)
2. Validate: `@` present, length ≥ 5, password ≥ 8 chars
3. `hash.GenerateFromPassword()` → Argon2id hash
4. `repo.CreateUser()` — transactional: inserts into `users` + `user_xp`
5. `jwtManager.GenerateAccessToken()` → 15-min JWT
6. `generateSecureRandomToken(32)` → 64-char hex random token
7. `repo.StoreRefreshToken()` → SHA-256 of token stored in `refresh_tokens`
8. Return `AuthResponse{User, Tokens}`

#### `Login(ctx, LoginRequest) → (*AuthResponse, error)`
Same as Register after step 3: fetches user by email, compares Argon2id hash. Returns same `AuthResponse` shape.

#### `Refresh(ctx, RefreshRequest) → (*TokensDTO, error)`
**Token rotation** — old refresh token is revoked, new pair issued:
1. SHA-256 hash the incoming token
2. `SELECT ... FOR UPDATE` — pessimistic lock on the token row
3. If already revoked → **revoke ALL tokens for that user** (theft detection!)
4. Revoke old token, issue new access + refresh token

#### `Logout(ctx, LogoutRequest) → error`
Simply sets `revoked_at = now()` on the matching refresh token row.

---

## 2. `user` Module

### Key Functions

#### `SwitchActiveExam(ctx, userID, examID) → (*SwitchExamResponse, error)`
This is the most interesting function in the user module:
1. Check Redis: if user is in a matchmaking queue, **atomically remove them** (can't switch exam mid-queue)
2. `repo.SwitchActiveExam()` — updates `users.active_exam_id` AND upserts a `user_ratings` row (Elo starts at 1200 for new exam)

---

## 3. `question` Module

### Key Functions

#### `GetRandomQuestionsForExam(ctx, examID, count, includeCorrect) → ([]QuestionDTO, error)`
Used by the Battle Engine when creating a room:
```sql
SELECT q.id, q.question_text, ...
FROM questions q
INNER JOIN exam_questions eq ON eq.question_id = q.id
WHERE eq.exam_id = $1 AND q.status = 'PUBLISHED'
ORDER BY RANDOM()
LIMIT $2
```
> [!WARNING]
> `ORDER BY RANDOM()` does a full table scan + sort on large question banks. This is a known performance issue (see Code Quality Review doc).

#### `ListQuestions()` — N+1 Query Problem
The list endpoint fetches questions, then for each question, makes a **separate DB call** to fetch options:
```go
for i := range questions {
    optRows, _ := r.db.Query(ctx, "SELECT ... FROM question_options WHERE question_id = $1", questions[i].ID)
}
```
For 20 questions this is 21 DB round-trips. This is a classic N+1 problem.

#### `BulkImport()` — Batch Insert
Builds raw SQL with parameterized placeholders in batches of 200/500 rows:
```sql
INSERT INTO questions (id, question_text, ...) VALUES ($1,$2,$3,...), ($6,$7,$8,...) ...
```
Much faster than individual INSERTs for seeding the question bank.

---

## 4. `practice` Module

### In-Memory Session State
The practice service maintains a `sessionState map[uuid.UUID]*sessionQueue` in memory.
When a session starts, the ordered question IDs are stored in memory.
`GetNextQuestion` reads from memory (no DB round-trip for ordering).

> [!WARNING]
> This in-memory state is **lost on server restart**. Active practice sessions become orphaned. On multi-instance deployments, the session state is **not shared** between instances.

### Key Flow
```
StartSession → repo.CreateSession() (picks N random questions from DB, stores in practice_sessions)
             → stores [questionID, ...] slice in memory
             → returns PracticeSessionDTO

GetNextQuestion → reads from memory, calls questionRepo.GetQuestionByID(includeCorrect=false)
               → strips is_correct + explanation from options (anti-cheat)

SubmitAnswer → repo.VerifyAnswer() (fetches correct option from DB)
            → repo.RecordAnswer() (inserts into practice_answers)
            → increments in-memory currIndex

CompleteSession → deletes from memory
               → repo.CompleteSession() (sets completed_at, recalculates stats)
```

---

## 5. `matchmaking` Module

### Three Components Working Together

```
matchmaking.Handler
    ↓ (HTTP requests)
matchmaking.Service
    ↓ (reads/writes Redis)
matchmaking.RedisQueueManager
    ↓ (Redis operations)
Redis Sorted Set

matchmaking.MatcherEngine ← runs independently (background ticker)
    ↓ (reads queue, creates battles)
matchmaking.RedisQueueManager
    ↓ + MatchCreatorFunc (closure defined in main.go)
battle.BattleEngine.CreateBattleRoom()
```

### Queue Key Structure
```
matchmaking:{exam_id}:{game_mode}:{language}
e.g. matchmaking:550e8400-e29b-41d4-a716-446655440000:QUICK_DUEL:en
```

### Dynamic Elo Tolerance Algorithm
Every 500ms the matcher runs. For each waiting player:
```
waitSeconds = (now - enqueuedAt) / 1000
tolerance = min(80 + (waitSeconds × 15), 400)
```

| Wait Time | Tolerance |
|---|---|
| 0 seconds | 80 Elo points |
| 10 seconds | 230 Elo points |
| 30 seconds | 400 Elo points (capped) |
| >60 seconds | Player is removed from queue |

This means: a 1600-rated player can match with a 1200-rated player after ~21 seconds.

### Distributed Lock Pattern
```go
locked1, _ := queueMgr.AcquireLock(ctx, p1.UserID, 5*time.Second)  // Redis SETNX
locked2, _ := queueMgr.AcquireLock(ctx, p2.UserID, 5*time.Second)
// If either fails → release both → skip this pair → try next iteration
```
This prevents two concurrent matcher ticks from both creating a battle for the same player.

---

## 6. `battle` Module — The Battle Engine

This is the most complex module. The engine is an **authoritative server-side state machine**.

### State Machine

```mermaid
stateDiagram-v2
    [*] --> WAITING : CreateBattleRoom (P1 only)
    WAITING --> MATCHED : P2 joins
    MATCHED --> STARTING : Both send player_ready
    STARTING --> IN_PROGRESS : 3-second countdown elapses
    IN_PROGRESS --> IN_PROGRESS : questions delivered one by one
    IN_PROGRESS --> COMPLETED : All questions answered
    COMPLETED --> RESULT_PUBLISHED : FinalizeBattle() called
    MATCHED --> CANCELLED : player disconnects
    WAITING --> EXPIRED : 60-second queue timeout
    IN_PROGRESS --> ABORTED : mid-game disconnect (not yet implemented)
```

> [!NOTE]
> The status values in the SQL schema (`battle_status` ENUM) show the full planned state machine. The actual engine currently transitions: MATCHED → STARTING → IN_PROGRESS → COMPLETED. The DB record is updated to 'COMPLETED' by `FinalizeBattle()`.

### In-Memory Room Structure
```go
type ActiveBattleRoom struct {
    ID            uuid.UUID
    P1, P2        *PlayerState       // Player scores, answers, ready state
    Questions     []QuestionDTO      // All questions pre-loaded
    CurrentQIndex int                // Which question we're on (-1 = not started)
    CurrentDeadline time.Time        // Server-authoritative answer deadline
    cancelTimer   context.CancelFunc // Can cancel server timer early
    mu            sync.RWMutex       // Protects concurrent access
}
```

### Answer Evaluation Flow
```
Both players submit (or timer fires)
  ↓
evaluateCurrentQuestion()
  ↓
gradePlayerAnswer() for each player:
  - Was answer correct? (compare selectedOptionID with correctOptID)
  - If correct: +100 base score
  - Speed bonus: MaxSpeedBonus × (1 - responseTime/totalDuration) = up to +50
  ↓
Persist answers to PostgreSQL (ASYNC goroutine — does not block)
  ↓
Broadcast "question_result" with correctOptionID + explanations
  ↓
3-second delay → next question
```

### Battle Completion
```
completeBattle()
  ↓
DetermineWinner() — 4-tier tiebreaking:
  1. Total score (higher wins)
  2. Correct answers count (more wins)
  3. Total response time (less wins)
  4. Perfect draw

CalculateEloRatings() — standard Elo formula:
  Expected_A = 1 / (1 + 10^((RatingB - RatingA)/400))
  DeltaA = K × (ActualScore - ExpectedScore)   [K=32]

FinalizeBattle() — single PostgreSQL transaction:
  1. UPDATE battles SET status='COMPLETED', winner_id, scores, completed_at
  2. UPDATE user_ratings: rating, wins/losses/draws, win_streak, best_win_streak
  3. UPDATE user_xp: total_xp + XP earned, recalculate current_level

Broadcast "battle_completed"
```

---

## 7. `websocket` Module

### Hub Architecture
```
Hub {
    clients:     map[userID → *Client]        // All connected users
    battleRooms: map[battleID → map[userID → *Client]]  // Per-battle rooms
    register:    chan *Client                  // New connection channel
    unregister:  chan *Client                  // Disconnect channel
    broadcast:   chan EventEnvelope            // Event delivery channel (buffer=100)
}
```

The Hub's `Run()` goroutine is a single-threaded event loop using `select`. All map mutations happen inside this loop, eliminating data races on the maps.

### Client Goroutines
Each WebSocket connection spawns **two goroutines**:
- `readPump()` — reads messages from client, dispatches to engine
- `writePump()` — sends events to client, sends WebSocket ping every 30s

### Anti-Cheat: Answer Stripping
When the Battle Engine calls `deliverNextQuestion()`, it strips `is_correct` from option data before broadcasting to clients:
```go
clientOptions = append(clientOptions, Option{
    ID:          o.ID,
    OptionLabel: o.OptionLabel,
    OptionText:  o.OptionText,
    // is_correct intentionally NOT included
})
```

---

## 8. `leaderboard` Module

### Three Analytics Queries

**Global Leaderboard** — Rank by total XP across all exams:
```sql
SELECT u.id, u.name, u.avatar_url, ux.total_xp, ux.current_level
FROM user_xp ux
INNER JOIN users u ON u.id = ux.user_id
ORDER BY ux.total_xp DESC
LIMIT $1 OFFSET $2
```

**Exam Leaderboard** — Rank by Elo rating within a specific exam:
```sql
SELECT ur.user_id, u.name, ur.rating, ur.total_battles, ur.wins, ur.win_streak
FROM user_ratings ur
INNER JOIN users u ON u.id = ur.user_id
WHERE ur.exam_id = $1
ORDER BY ur.rating DESC
```

**Topic Analytics** — Identify weak topics by accuracy:
```sql
SELECT t.name, s.name, COUNT(ba.id), SUM(CASE WHEN ba.is_correct THEN 1 ELSE 0 END)
FROM battle_answers ba
INNER JOIN question_topics qt ON qt.question_id = ba.question_id
INNER JOIN topics t ON t.id = qt.topic_id
INNER JOIN subjects s ON s.id = t.subject_id
WHERE ba.user_id = $1
GROUP BY t.id, t.name, s.name
```
A topic is flagged as `IsWeakTopic = true` if accuracy < 50% with at least 3 answered questions.

---

## Dependency Injection Pattern

All dependencies flow **downward** through constructor functions. There are no global variables.

```go
// main.go wires everything together:
pgPool      → authRepo, userRepo, questionRepo, battleRepo, ...
jwtManager  → authService, wsHandler, authMiddleware
redisClient → wsHub, battleEngine, userService, queueMgr
questionRepo → practiceRepo, battleEngine
battleEngine → matchCreator (closure), wsHandler
queueMgr    → matcherEngine, matchService
```

This makes each component independently testable by substituting mock implementations.

