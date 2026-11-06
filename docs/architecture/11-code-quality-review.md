# 11 — Code Quality Review

## Summary

This is an honest architectural review of ExamArena's backend. Issues are classified by severity and include concrete improvement suggestions. **No files have been modified.**

---

## CRITICAL Issues

### C1: Question Management Has No Authentication
**Files:** [`internal/question/handler.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/question/handler.go), [`cmd/api/main.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/cmd/api/main.go)

```go
// main.go — no authMW applied to question routes
if questionHandler != nil {
    api.Mount("/questions", questionHandler.Routes())  // ← PUBLIC!
}
```

Any unauthenticated user can:
- Create questions (`POST /questions`)
- Bulk import thousands of questions (`POST /questions/bulk-import`)
- Archive/publish questions (`PATCH /questions/{id}/status`)

**Fix:** Apply `authMW` and add an admin role check to all question write endpoints.

---

### C2: Exam Management Has No Authentication
**File:** [`cmd/api/main.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/cmd/api/main.go)

```go
if examHandler != nil {
    api.Mount("/exams", examHandler.Routes())  // ← PUBLIC CREATE!
}
```

Anyone can create new exams (`POST /exams`).

**Fix:** Restrict `POST /exams` to admin users.

---

### C3: No Rate Limiting on Auth Endpoints
**File:** [`internal/auth/handler.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/auth/handler.go)

There is no rate limiting. An attacker can make unlimited login attempts, enabling brute-force password attacks.

**Fix:** Add a rate limiting middleware using an in-memory or Redis-based token bucket. Chi has `chi/middleware` rate limiters, or use `golang.org/x/time/rate`.

---

### C4: CORS Wildcard + Credentials
**File:** [`cmd/api/main.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/cmd/api/main.go)

```go
AllowedOrigins:   []string{"*"},
AllowCredentials: true,
```

Combining `AllowedOrigins: *` with `AllowCredentials: true` is explicitly disallowed by the CORS spec for browsers. While browsers enforce this, this configuration is confusing and potentially vulnerable.

**Fix:**
```go
AllowedOrigins: []string{"https://examarena.com", "https://app.examarena.com"},
```

---

## HIGH Issues

### H1: N+1 Database Query in `ListQuestions`
**File:** [`internal/question/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/question/repository.go) — lines 223-238

```go
// For each of 20 questions, makes a separate DB round-trip for options
for i := range questions {
    optRows, _ := r.db.Query(ctx, "SELECT ... FROM question_options WHERE question_id = $1", questions[i].ID)
}
```

For 20 questions → 21 database queries. For 100 questions → 101 queries.

**Fix:** Use a single JOIN query and group results in Go:
```sql
SELECT q.id, ..., o.id, o.option_text, ...
FROM questions q
LEFT JOIN question_options o ON o.question_id = q.id
WHERE q.id = ANY($1::uuid[])
ORDER BY q.id, o.sort_order
```

---

### H2: N+1 Query in `GetRandomQuestionsForExam`
**File:** [`internal/question/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/question/repository.go) — lines 272-289

Same pattern — fetches 5 or 10 questions for a battle, then fetches options for each separately: 6-11 total DB queries per battle creation.

**Fix:** Same as H1 — batch with `WHERE question_id = ANY($1::uuid[])`.

---

### H3: `ORDER BY RANDOM()` Performance
**File:** [`internal/question/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/question/repository.go) — line 250

```sql
ORDER BY RANDOM() LIMIT $2
```

PostgreSQL's `ORDER BY RANDOM()` does a **full table scan** to generate random order, then picks the top N. With a large question bank (10,000+ questions), this becomes slow.

**Fix:** Use the `TABLESAMPLE SYSTEM` clause or a random offset approach:
```sql
SELECT q.* FROM questions q
INNER JOIN exam_questions eq ON eq.question_id = q.id
WHERE eq.exam_id = $1 AND q.status = 'PUBLISHED'
  AND q.id > (SELECT id FROM questions ORDER BY RANDOM() LIMIT 1)
LIMIT $2
```
Or maintain a materialized view of question pools.

---

### H4: Practice Session State Lost on Restart
**File:** [`internal/practice/service.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/practice/service.go)

```go
type practiceService struct {
    sessionState map[uuid.UUID]*sessionQueue  // In-memory only!
}
```

If the server restarts or a request goes to a different Cloud Run instance, the session state is gone. The user gets `ErrSessionNotFound`.

**Fix:** Store session state in Redis with a TTL:
```
Redis key: practice:session:{sessionID}
Value: JSON{questions: [...], currIndex: 5}
TTL: 2 hours
```

---

### H5: No Input Validation Library
**Files:** All `handler.go` files

The only validation is:
- `email` contains `@` and length ≥ 5
- `password` length ≥ 8
- UUID parsing for path params

No validation for: empty strings, name length limits, XSS-prone content in question text, option count per question, etc.

**Fix:** Add `github.com/go-playground/validator/v10` for struct-level validation with tags:
```go
type RegisterRequest struct {
    Name  string `json:"name" validate:"required,min=2,max=150"`
    Email string `json:"email" validate:"required,email"`
    // ...
}
```

---

### H6: Weak Default JWT Secret
**File:** [`internal/config/config.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/config/config.go)

```go
JWTSecret: getEnv("JWT_SECRET", "super-secret-examarena-key-change-in-production-12345"),
```

If `JWT_SECRET` env var is not set, this predictable default is used. Any attacker knowing this default can forge valid JWTs.

**Fix:** Remove the default value and `log.Fatal` if the env var is not set:
```go
secret := os.Getenv("JWT_SECRET")
if secret == "" {
    log.Fatal("JWT_SECRET environment variable is required")
}
```

---

## MEDIUM Issues

### M1: Unused Database Tables
**File:** [`database/migrations/001_initial_schema.sql`](file:///c:/Users/chann/Projects/Exam-Arena/database/migrations/001_initial_schema.sql)

The following tables are defined in the schema but **never written to** in application code:
- `xp_transactions` — planned XP ledger
- `rating_history` — planned rating change history
- `admin_users` — admin accounts exist in DB but no admin API
- `audit_logs` — admin audit trail
- `question_translations` — i18n for questions
- `question_option_translations` — i18n for options

These are valuable features but their absence means the schema has tables that accumulate no data.

---

### M2: Error Swallowing in `FinalizeBattle`
**File:** [`internal/battle/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/battle/repository.go)

```go
_, _ = tx.Exec(ctx, updateP1, ...)   // ← error silently discarded!
_, _ = tx.Exec(ctx, updateP2, ...)   // ← error silently discarded!
_, _ = tx.Exec(ctx, updateXP, p1, p1XP)  // ← silently discarded!
_, _ = tx.Exec(ctx, updateXP, p2, p2XP)  // ← silently discarded!
```

If a user rating update fails (e.g., the user doesn't have a `user_ratings` row), the error is silently discarded. The battle will show as "COMPLETED" but ratings won't update.

**Fix:** Log errors and handle them. At minimum use `log.Printf("warning: failed to update user ratings: %v", err)`.

---

### M3: `matchmaking` and `challenges` Routes Double-Mounted
**File:** [`cmd/api/main.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/cmd/api/main.go)

```go
api.Mount("/matchmaking", matchHandler.Routes(authMW))
api.Mount("/challenges", matchHandler.Routes(authMW))  // Same handler, duplicate!
```

Both `/matchmaking/*` and `/challenges/*` reach the same handler. This creates confusion about the canonical URL.

**Fix:** Remove `/challenges` mount and document that challenge endpoints live under `/matchmaking/challenges/*`.

---

### M4: No Pagination in `ListQuestions`
**File:** [`internal/question/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/question/repository.go)

The count returned is `int64(len(questions))` — the count of the current page, not the total matching rows. The `Paginated` response helper cannot calculate total pages correctly.

**Fix:** Execute a separate `COUNT(*)` query or use `COUNT(*) OVER()` window function.

---

### M5: Potential Race Condition in Practice Session
**File:** [`internal/practice/service.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/practice/service.go)

The `SubmitAnswer` function reads `sessionState` with `RLock`, then separately locks with `Lock` to increment `currIndex`. Between the read and write, another goroutine could submit a concurrent answer, leading to double-advance of the index.

**Fix:** Use a single `Lock` for the entire submit operation.

---

### M6: Battle Engine Rooms Never Cleaned Up on Disconnect
**File:** [`internal/battle/engine.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/battle/engine.go)

If a player disconnects during a battle, the room stays in memory forever (or until `completeBattle()` is called). The battle_status enum has `ABORTED` for mid-game disconnects, but it is not implemented.

**Fix:** Implement a disconnect handler that either:
1. Waits 30 seconds for reconnect (using the reconnect token already stored in Redis)
2. If no reconnect, aborts the battle and awards the win to the remaining player

---

## LOW Issues

### L1: No Tests for Core Business Logic
**Files:** Existing test files

There are test files for:
- `pkg/hash/argon2_test.go`
- `pkg/jwt/jwt_test.go`
- `internal/auth/auth_test.go`
- `internal/battle/scoring_test.go`
- `internal/exam/exam_test.go`
- `internal/question/question_test.go`
- `internal/user/user_test.go`

However, there are **no tests** for:
- Matchmaking logic (most complex algorithm)
- Battle engine state machine
- Practice session flow
- Leaderboard queries

**Fix:** Add integration tests with a test PostgreSQL database and Redis.

---

### L2: Reconnect Token Stored in Redis but Never Used
**File:** [`internal/battle/engine.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/battle/engine.go)

```go
// Tokens are SET but never validated/consumed anywhere
e.redisClient.Set(ctx, fmt.Sprintf("battle:%s:reconnect:%s", battleID, p1ID), p1Token, 10*time.Minute)
```

The reconnect token infrastructure exists but no WebSocket handler checks it on reconnection.

---

### L3: `selected_value` for NUMERICAL Answers Not Scored
**File:** [`internal/battle/engine.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/battle/engine.go)

```go
func (e *BattleEngine) gradePlayerAnswer(p *PlayerState, ...) PlayerAnswerSummary {
    if p.LastAnswer != nil && p.LastAnswer.SelectedOptionID != nil {
        // Only MCQ is handled — numerical answer scoring is missing!
    }
}
```

Numerical questions (`question_type = 'NUMERICAL'`) are not supported in the battle engine — only MCQ answers are graded.

---

### L4: No Request ID / Correlation ID
There is no request tracing. When debugging logs across multiple requests, there's no way to correlate log lines to a specific request.

**Fix:** Add a request ID middleware that generates a UUID per request and includes it in log output.

---

## Summary Table

| ID | Severity | Issue | File |
|---|---|---|---|
| C1 | 🔴 CRITICAL | Question API has no auth | `question/handler.go` |
| C2 | 🔴 CRITICAL | Exam creation has no auth | `main.go` |
| C3 | 🔴 CRITICAL | No rate limiting on auth | `auth/handler.go` |
| C4 | 🔴 CRITICAL | CORS wildcard + credentials | `main.go` |
| H1 | 🟠 HIGH | N+1 query in ListQuestions | `question/repository.go` |
| H2 | 🟠 HIGH | N+1 query in GetRandomQuestions | `question/repository.go` |
| H3 | 🟠 HIGH | ORDER BY RANDOM() performance | `question/repository.go` |
| H4 | 🟠 HIGH | Practice state lost on restart | `practice/service.go` |
| H5 | 🟠 HIGH | No input validation library | All handlers |
| H6 | 🟠 HIGH | Weak default JWT secret | `config/config.go` |
| M1 | 🟡 MEDIUM | 6 unused schema tables | Schema |
| M2 | 🟡 MEDIUM | Errors swallowed in FinalizeBattle | `battle/repository.go` |
| M3 | 🟡 MEDIUM | Duplicate route mount | `main.go` |
| M4 | 🟡 MEDIUM | Incorrect pagination count | `question/repository.go` |
| M5 | 🟡 MEDIUM | Race condition in practice | `practice/service.go` |
| M6 | 🟡 MEDIUM | No disconnect/abort handling | `battle/engine.go` |
| L1 | 🟢 LOW | Missing tests for core modules | Test files |
| L2 | 🟢 LOW | Reconnect tokens unused | `battle/engine.go` |
| L3 | 🟢 LOW | NUMERICAL answers not scored | `battle/engine.go` |
| L4 | 🟢 LOW | No request correlation IDs | Middleware |

