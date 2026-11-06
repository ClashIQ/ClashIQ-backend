# 13 — Learning Roadmap

## Goal

After completing this roadmap, you should be able to:
- Explain the entire ExamArena architecture in a technical interview
- Draw the HLD and ER diagram on a whiteboard from memory
- Trace any API request through the full call stack
- Read and understand any Go file in this codebase
- Independently implement a new feature (e.g., user blocking, notifications)
- Debug production issues by reading logs and understanding the data model

---

## Level 1: Basic Go Syntax (Week 1-2)

**Goal:** Read and understand any Go file without getting confused by syntax.

### Topics
1. **Variables and types** — `var`, `:=`, `string`, `int`, `bool`, `float64`
2. **Structs** — defining and using them (every `dto.go` and `repository.go`)
3. **Functions** — multiple return values, named returns
4. **Pointers** — `*`, `&`, when to use them
5. **If/else and error handling** — Go's `if err != nil` pattern
6. **Loops** — `for`, `range` over slices and maps
7. **Slices and maps** — `make()`, append, len, cap

### Exercises Using This Codebase

**Exercise 1.1:** Read [`pkg/response/response.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/pkg/response/response.go) and explain:
- What does the `Response` struct look like?
- What does `json:"data,omitempty"` mean?
- Why does `JSON()` take `interface{}` as the data type?

**Exercise 1.2:** Read [`internal/auth/dto.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/auth/dto.go) and answer:
- Why is `ActiveExamID *uuid.UUID` (pointer) while `Name string` is not?
- Write your own `ChangePasswordRequest` struct with appropriate fields and JSON tags.

**Exercise 1.3:** Read [`internal/battle/scoring.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/battle/scoring.go) and:
- Trace `CalculateSpeedBonus(true, 15000, 30)` manually — what is the result?
- Trace `CalculateEloRatings(1200, 1200, 1.0)` manually — what are deltaA and deltaB?

---

## Level 2: Understanding the Project Architecture (Week 2-3)

**Goal:** Be able to explain what every module does and how they connect.

### Topics
1. **Interfaces** — why they enable testability and flexibility
2. **Dependency injection** — the constructor pattern (`NewService`, `NewHandler`)
3. **HTTP handlers** — `http.ResponseWriter`, `*http.Request`, status codes
4. **JSON encode/decode** — `json.NewDecoder`, `json.Marshal`
5. **Chi router** — `r.Get`, `r.Post`, `r.Route`, `r.Use`, `chi.URLParam`
6. **Middleware** — what it is, how it chains

### Exercises Using This Codebase

**Exercise 2.1:** Draw on paper:
- The 3-layer architecture (Handler → Service → Repository)
- For the `auth` module, draw the dependencies between the 4 files
- Show how `main.go` wires everything together

**Exercise 2.2:** Read [`internal/middleware/auth.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/middleware/auth.go) and explain:
- How does `AuthMiddleware` receive `jwtManager` even though it's called without arguments later?
- What is a **closure** and how is it used here?
- After the middleware runs, how does a handler know the user's ID?

**Exercise 2.3:** Read [`cmd/api/main.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/cmd/api/main.go) lines 1-100 and:
- List all the things that happen before the HTTP server starts
- Explain why `authHandler` starts as `nil` and might stay nil
- What is `defer pgPool.Close()` doing and when does it run?

**Exercise 2.4:** Whiteboard exercise:
- Draw the complete request lifecycle for `POST /api/v1/auth/login`
- Include: Chi Router → Middleware → Handler → Service → Repository → PostgreSQL → Response

---

## Level 3: Database and API Implementation (Week 3-4)

**Goal:** Read and understand all SQL queries; design new database tables and APIs.

### Topics
1. **SQL fundamentals** — SELECT, JOIN, WHERE, GROUP BY, ORDER BY
2. **PostgreSQL specifics** — UUID, TIMESTAMPTZ, JSONB, ENUMs
3. **pgx patterns** — `QueryRow().Scan()`, `Query()`, `Exec()`, `rows.Close()`
4. **Transactions** — `Begin()`, `Commit()`, `Rollback()`, `defer`
5. **Parameterized queries** — `$1, $2` syntax and why it's SQL-injection-safe
6. **Connection pooling** — what `pgxpool` does

### Exercises Using This Codebase

**Exercise 3.1:** Read [`internal/auth/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/auth/repository.go) and answer:
- Why does `CreateUser` use a transaction while `GetUserByEmail` does not?
- In `ValidateAndRevokeRefreshToken`, what does `FOR UPDATE` do?
- What happens if `tx.Commit()` fails after `tx.Exec()` already succeeded?

**Exercise 3.2:** Read the `FinalizeBattle` function in [`internal/battle/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/battle/repository.go) and:
- List all 4 database operations that happen inside the transaction
- Why are errors from `tx.Exec` being ignored (`_, _ = ...`)? Is this correct?
- Write the fixed version that properly handles errors

**Exercise 3.3:** ER Diagram exercise:
- Without looking at the docs, draw the relationships between: `users`, `battles`, `battle_answers`, `user_ratings`, `exams`
- Identify which is a M:N relationship and which junction table serves it

**Exercise 3.4:** New feature design:
- Design a "daily challenge" feature: one special question per day, all users compete for the same question
- What tables would you need?
- What API endpoints?
- Write the SQL schema for the new tables

---

## Level 4: Advanced Go Concepts (Week 4-5)

**Goal:** Understand the concurrent, real-time aspects of the codebase.

### Topics
1. **Goroutines** — lightweight threads, `go func()`
2. **Channels** — buffered and unbuffered, sending and receiving
3. **Select** — waiting on multiple channels
4. **Mutex** — `sync.Mutex` and `sync.RWMutex`
5. **Context** — `WithTimeout`, `WithCancel`, `WithValue`
6. **time.AfterFunc** — delayed execution
7. **WebSockets** — upgrade, read pump, write pump

### Exercises Using This Codebase

**Exercise 4.1:** Read [`internal/websocket/hub.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/websocket/hub.go) and explain:
- Why does the Hub use channels (`register`, `unregister`, `broadcast`) instead of calling methods directly on maps?
- Why is the map access inside the `Run()` goroutine safe without a mutex?
- What would happen if `broadcast` channel was unbuffered (no buffer size)?

**Exercise 4.2:** Read the `Start()` and `matchTick()` functions in [`internal/matchmaking/matcher.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/matchmaking/matcher.go) and:
- Draw a timeline showing what happens when two players both join at the same time
- Why are distributed Redis locks needed even though there's only one matcher goroutine?
- What would happen if the ticker interval was 5 seconds instead of 500ms?

**Exercise 4.3:** Read the Battle Engine `SubmitAnswer` function in [`internal/battle/engine.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/battle/engine.go) and:
- Identify all the shared state being accessed
- Identify all the mutex operations
- What would happen (race condition) if `mu.Lock()` was removed?
- Why does `evaluateCurrentQuestion` run in a goroutine (`go e.evaluateCurrentQuestion(...)`) when both players answer?

**Exercise 4.4:** Trace the `time.AfterFunc` chain:
- Starting from `MarkPlayerReady()`, trace all the `time.AfterFunc` calls that happen throughout a 5-question battle
- Draw a timeline from "both players ready" to "battle_completed" showing all the timers

---

## Level 5: Debugging and Feature Implementation (Week 5-6)

**Goal:** Be able to independently debug issues and implement new features.

### Topics
1. Reading Go stack traces
2. Finding data flow through `context`
3. Using the `log` package strategically
4. Database query debugging
5. Race condition identification

### Exercises Using This Codebase

**Exercise 5.1:** Debugging exercise:
A user reports: "I joined a battle but never received the first question."
- List all the possible points of failure between `join_queue` and `question_received`
- Write the log statements you would add to narrow it down
- What Redis keys would you check?

**Exercise 5.2:** Implement a new feature:
Add a `GET /api/v1/battles/{id}/answers` endpoint that returns all answers for a completed battle (for the authenticated user only).

You need to:
1. Add a `GetBattleAnswers(ctx, battleID, userID)` method to `battle.Repository` interface
2. Implement it in `pgRepository` with the correct SQL
3. Add a DTO (`BattleAnswerDTO`)
4. Add a service method
5. Add a handler method
6. Register the route in `battle.Handler.Routes()`

**Exercise 5.3:** Security fix:
Implement the fix for C1 (question management has no auth):
- Read the existing auth middleware code
- Add auth middleware to the question routes
- Think about: should ALL question endpoints require auth, or just write endpoints?

**Exercise 5.4:** Architecture exercise — whiteboard:
Draw these from memory without looking at any files:
1. The HLD (High-Level Design) showing all components
2. The ER diagram (focus on: users, battles, questions, ratings)
3. The WebSocket message flow from "join_battle" to "question_received"
4. The matchmaking flow from "join queue" to "battle_matched"

---

## Interview Preparation Guide

### Questions You Should Be Able to Answer

**Architecture:**
- "Explain your backend architecture at a high level."
- "Why did you use Redis in this project? What specifically does it store?"
- "How do you handle real-time communication between players?"
- "How does your system scale to multiple server instances?"

**Database:**
- "Walk me through your database schema."
- "What are the relationships between users and battles?"
- "How do you prevent duplicate answers in battle_answers?"
- "Explain how the Elo rating system works in your database."

**Security:**
- "How are passwords stored?"
- "Explain your JWT authentication flow."
- "What is token rotation and why is it important?"
- "What security vulnerabilities does your application have?"

**Go-specific:**
- "What is a goroutine and when did you use one?"
- "How do you handle concurrent access to the in-memory battle rooms?"
- "Explain how channels work in your WebSocket hub."
- "What is a context and why do you pass it everywhere?"

**Problem-solving:**
- "How would you handle a player disconnecting mid-battle?"
- "How would you add a spectator mode?"
- "How would you add push notifications when a friend challenges you?"
- "If the question bank gets very large (1M+ questions), how would you fix ORDER BY RANDOM()?"

---

## Recommended Resources

| Resource | Purpose |
|---|---|
| [Tour of Go](https://tour.golang.org) | Interactive Go basics |
| [Go by Example](https://gobyexample.com) | Practical examples of every concept |
| [Effective Go](https://go.dev/doc/effective_go) | Official best practices |
| [pgx documentation](https://pkg.go.dev/github.com/jackc/pgx/v5) | PostgreSQL driver used in this project |
| [Chi documentation](https://go-chi.io) | HTTP router used in this project |
| [Redis commands](https://redis.io/commands) | ZADD, HSET, SETNX, EXPIRE used here |
| [JWT Introduction](https://jwt.io/introduction) | How JWT works |
| [Argon2 paper](https://www.password-hashing.net/argon2-specs.pdf) | Why Argon2id is secure |

---

## Progress Checklist

### Level 1
- [ ] Can read a Go file without getting confused by `:=`, `*`, `&`
- [ ] Understand struct fields and JSON tags
- [ ] Can manually trace a simple function (like `CalculateSpeedBonus`)

### Level 2
- [ ] Can explain the Handler → Service → Repository pattern
- [ ] Understand how middleware works in Chi
- [ ] Can draw the dependency graph for any module

### Level 3
- [ ] Can read any SQL query in the codebase and explain what it does
- [ ] Understand when and why to use transactions
- [ ] Can draw the ER diagram from memory (at least the core 8 tables)

### Level 4
- [ ] Can explain why goroutines + channels are used in the WebSocket hub
- [ ] Understand the mutex pattern in the Battle Engine
- [ ] Can trace the timer chain in a full battle sequence

### Level 5
- [ ] Can independently implement a new API endpoint end-to-end
- [ ] Can debug a production issue given logs
- [ ] Can explain the entire system in a 10-minute technical interview

