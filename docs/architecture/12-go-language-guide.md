# 12 — Go Language Guide

## Introduction

This guide explains the Go concepts used in ExamArena's codebase, with examples drawn from the actual source files. It is written for developers who understand programming but are new to Go.

---

## 1. Packages and Imports

**What is a package?** In Go, every file starts with `package <name>`. All files in the same directory belong to the same package. A package is a collection of related code.

```go
// internal/auth/handler.go
package auth   // ← This file belongs to the "auth" package

import (
    "encoding/json"              // Standard library: JSON encoding
    "errors"                     // Standard library: error creation
    "net/http"                   // Standard library: HTTP types

    "github.com/examarena/backend/pkg/response"  // Our own package
    "github.com/go-chi/chi/v5"                   // Third-party router
)
```

**Key rule:** Only names starting with an uppercase letter are exported (visible outside the package). `Handler` is exported; `authService` is not.

---

## 2. Structs — Your Data Models

A struct is like a class with only fields (no methods yet).

```go
// internal/auth/repository.go
type UserRecord struct {
    ID                uuid.UUID   // The user's unique ID
    Name              string      // "Rahul Sharma"
    Email             string      // "rahul@example.com"
    PasswordHash      string      // The Argon2id hash
    ActiveExamID      *uuid.UUID  // The * means this can be nil (nullable!)
    AvatarURL         *string     // Also nullable
    PreferredLanguage string      // "en", "hi"
    XP                int
    Level             int
    CreatedAt         time.Time
    UpdatedAt         time.Time
}
```

**The `*` (pointer) syntax:** `*uuid.UUID` means "a pointer to a uuid.UUID, or nil." Use this for nullable database fields. `*string` and `*uuid.UUID` correspond to `NULL` in SQL.

---

## 3. Interfaces — Contracts

An interface defines what methods something **must have**, without saying how they work.

```go
// internal/auth/service.go
type Service interface {
    Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error)
    Login(ctx context.Context, req LoginRequest) (*AuthResponse, error)
    Refresh(ctx context.Context, req RefreshRequest) (*TokensDTO, error)
    Logout(ctx context.Context, req LogoutRequest) error
}
```

This says: "anything called a Service MUST have these 4 methods."

Then the **concrete implementation**:
```go
type authService struct {
    repo          Repository
    jwtManager    *jwt.Manager
    refreshExpiry time.Duration
}

func (s *authService) Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error) {
    // actual implementation here
}
```

The Handler holds a `Service` interface, not the concrete `authService`:
```go
type Handler struct {
    service Service  // ← interface type, not *authService
}
```

**Why?** For testing! In tests, you can pass a `MockService` instead of the real one.

---

## 4. Methods and Receivers

In Go, functions attached to types are called methods. The "receiver" is the type the method belongs to.

```go
// (h *Handler) means: this method belongs to Handler, accessed via pointer
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
    // h is the Handler instance
    // h.service is the Service stored in this Handler
}
```

Equivalent in other languages:
```python
# Python equivalent
class Handler:
    def register(self, w, r):
        self.service.register(...)
```

**Pointer vs value receiver:**
- `(h *Handler)` — pointer receiver. Can modify the Handler. Used for large structs.
- `(h Handler)` — value receiver. Works on a copy. Used for small structs.

In ExamArena, all receivers are pointer receivers (`*`) because the structs hold references to DB connections.

---

## 5. Error Handling

Go does not have exceptions. Functions return errors as a second value.

```go
// Every function that can fail returns (result, error)
user, err := s.repo.GetUserByEmail(ctx, req.Email)
if err != nil {
    return nil, ErrInvalidCredentials  // Return early on error
}
// If we're here, err == nil, user is valid
```

**Sentinel errors** — predefined errors to compare against:
```go
var ErrUserAlreadyExists = errors.New("a user with this email already exists")

// Later, check if a specific error occurred:
if errors.Is(err, ErrUserAlreadyExists) {
    response.Error(w, http.StatusConflict, "USER_EXISTS", err.Error())
    return
}
```

**Error wrapping:**
```go
return nil, fmt.Errorf("could not fetch questions for exam: %w", err)
// The %w verb wraps the original error, preserving it for errors.Is() checks
```

---

## 6. Pointers

A pointer stores the **memory address** of a variable, not the value itself.

```go
user := &UserRecord{}   // & creates a pointer to a new UserRecord
                        // user is *UserRecord (pointer to UserRecord)

func NewRepository(db *pgxpool.Pool) Repository {
    return &pgRepository{db: db}  // Returns pointer to new struct
}
```

**When to use pointers:**
- Large structs (avoid copying)
- When the value needs to be shared/modified
- Nullable values (`*string` can be nil, `string` cannot)

```go
// Dereferencing: use * to get the value at the pointer
battleID := &uuid.UUID{...}
fmt.Println(*battleID)  // Gets the UUID value
```

---

## 7. JSON Struct Tags

```go
type RegisterRequest struct {
    Name              string `json:"name"`
    Email             string `json:"email"`
    Password          string `json:"password"`
    PreferredLanguage string `json:"preferred_language"`
}
```

The backtick strings (`json:"name"`) are **struct tags** — metadata attached to fields.

When Go encodes this struct to JSON:
```
Name → "name"           (lowercase in JSON)
PreferredLanguage → "preferred_language"   (snake_case)
```

Special tags:
```go
Data interface{} `json:"data,omitempty"`   // omit field if nil/empty
Error *ErrorItem  `json:"error,omitempty"` // omit if nil
```

---

## 8. Context — Cancellation and Deadlines

`context.Context` is passed to every function that does I/O (database, Redis, HTTP). It carries:
- A **deadline** (cancel if takes too long)
- A **cancellation signal** (cancel if parent stopped caring)
- **Request-scoped values** (like the user ID after JWT validation)

```go
// In main.go — 10-second deadline for startup connections
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

pgPool, err := database.NewPostgresPool(ctx, ...)  // If this takes >10s → cancel
```

```go
// Storing a value in context (middleware/auth.go)
ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)

// Retrieving it later (handlers)
userID, ok := ctx.Value(UserIDKey).(uuid.UUID)
```

---

## 9. Goroutines — Concurrent Execution

A goroutine is a lightweight thread managed by Go's runtime.

```go
// Start a goroutine with the "go" keyword
go wsHub.Run(context.Background())   // Runs concurrently, doesn't block main

// In battle/engine.go — persist answers without blocking the response
go func() {
    _ = e.repo.RecordAnswer(context.Background(), ...)
    _ = e.repo.RecordAnswer(context.Background(), ...)
}()  // The () at the end immediately invokes this anonymous function
```

**Why goroutines for answer persistence?** Recording answers to the database takes ~5-20ms. Without a goroutine, the battle event loop would pause. With a goroutine, the event result is broadcast immediately while the database write happens concurrently.

---

## 10. Channels — Communication Between Goroutines

Channels are pipes for sending data between goroutines.

```go
// hub.go — Hub uses channels for thread-safe communication
type Hub struct {
    register   chan *Client        // Send a new client here to register
    unregister chan *Client        // Send a client here to unregister
    broadcast  chan EventEnvelope  // Send events here to broadcast
}

// Sending to a channel
h.broadcast <- env   // "Put this event envelope into the broadcast channel"

// Receiving from a channel (in Hub's Run() goroutine)
case env := <-h.broadcast:
    h.dispatchToLocalRoom(env)
```

**Buffered channels:**
```go
broadcast: make(chan EventEnvelope, 100)  // Can hold 100 events before blocking
send:       make(chan []byte, 256)         // Per-client outbox buffer
```

---

## 11. Select Statement — Waiting on Multiple Channels

`select` is like a `switch` for channels — it picks whichever channel is ready first.

```go
// matcher.go — MatcherEngine loop
func (m *MatcherEngine) Start(ctx context.Context) {
    ticker := time.NewTicker(500 * time.Millisecond)
    go func() {
        for {
            select {
            case <-m.stopCh:        // If stop signal received → exit
                ticker.Stop()
                return
            case <-ticker.C:        // If 500ms elapsed → run matching
                m.matchTick(ctx)
            }
        }
    }()
}
```

```go
// battle/engine.go — cancel timer when both players answered
select {
case <-timerCtx.Done():
    return  // Timer was cancelled (both answered early)
default:
    e.evaluateCurrentQuestion(ctx, battleID)  // Timer expired naturally
}
```

---

## 12. Mutex — Protecting Shared State

A Mutex (mutual exclusion lock) prevents two goroutines from modifying shared data simultaneously.

```go
// battle/engine.go
type ActiveBattleRoom struct {
    mu sync.RWMutex  // The lock
    // ... other fields
}

// RLock/RUnlock for READ operations (multiple readers OK)
e.roomsMu.RLock()
room, exists := e.rooms[battleID]
e.roomsMu.RUnlock()

// Lock/Unlock for WRITE operations (exclusive access)
room.mu.Lock()
room.P1.IsReady = true
room.mu.Unlock()
```

**Without mutex:** Two goroutines could both read `P1.IsReady = false`, then both set it to `true`, missing each other's updates.

**RWMutex:** More efficient than a plain Mutex — allows multiple concurrent reads, but writes require exclusive access.

---

## 13. Defer — Cleanup Guaranteed

`defer` schedules a function call to run when the surrounding function returns, **regardless of how it returns** (normal or error).

```go
// internal/auth/repository.go
func (r *pgRepository) CreateUser(...) (*UserRecord, error) {
    tx, err := r.db.Begin(ctx)
    if err != nil { return nil, err }
    defer tx.Rollback(ctx)  // ← ALWAYS runs when CreateUser returns
    
    // ... do work ...
    
    if err := tx.Commit(ctx); err != nil { return nil, err }
    return user, nil
    // After Commit succeeds, Rollback() is still called, but it's a no-op
    // If anything fails before Commit, Rollback() properly undoes changes
}
```

```go
// pattern for closing resources
rows, err := r.db.Query(...)
defer rows.Close()  // Always close rows, even if an error occurs later
```

---

## 14. HTTP Handlers

The standard Go HTTP handler signature:
```go
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
    // w = where you write the response
    // r = the incoming request (body, headers, URL params)
}
```

**Reading JSON body:**
```go
var req RegisterRequest
if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
    response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed JSON")
    return
}
```

**Reading URL parameters (Chi):**
```go
// Route: r.Get("/{id}", h.GetBattle)
idStr := chi.URLParam(r, "id")  // Gets the {id} from URL
battleID, err := uuid.Parse(idStr)
```

**Reading query parameters:**
```go
// URL: /battles/history?limit=20&offset=40
limitStr := r.URL.Query().Get("limit")
```

---

## 15. Dependency Injection Pattern

ExamArena uses **constructor functions** to inject dependencies:

```go
// Constructor: takes dependencies as parameters, returns concrete type
func NewService(repo Repository, jwtManager *jwt.Manager, refreshExpiry time.Duration) Service {
    return &authService{
        repo:          repo,
        jwtManager:    jwtManager,
        refreshExpiry: refreshExpiry,
    }
}
```

In `main.go`, everything is wired together:
```go
authRepo    := auth.NewRepository(pgPool)        // DB → Repo
authService := auth.NewService(authRepo, jwtManager, cfg.JWTRefreshExpiry)  // Repo → Service
authHandler := auth.NewHandler(authService)       // Service → Handler
```

This is **manual dependency injection** — no framework needed.

---

## 16. time.AfterFunc — Scheduling Callbacks

```go
// Schedule work to run after a delay, in a new goroutine
time.AfterFunc(3*time.Second, func() {
    e.deliverNextQuestion(context.Background(), battleID)
})
```

This is used in the Battle Engine for:
- 3-second countdown before first question
- 3-second result display after each question
- Question timer (30 seconds + 500ms buffer)

---

## 17. Closures — Functions That Capture Variables

```go
// main.go — matchCreator is a closure that captures pgPool, battleEngine
matchCreator := func(ctx context.Context, examID uuid.UUID, mode string, p1, p2 uuid.UUID) (*uuid.UUID, error) {
    var r1, r2 int
    // pgPool is "captured" from the outer scope
    _ = pgPool.QueryRow(ctx, "SELECT COALESCE(rating, 1200) FROM user_ratings WHERE user_id = $1 AND exam_id = $2", p1, examID).Scan(&r1)
    _ = pgPool.QueryRow(ctx, "SELECT COALESCE(rating, 1200) FROM user_ratings WHERE user_id = $1 AND exam_id = $2", p2, examID).Scan(&r2)
    // battleEngine is also captured
    return battleEngine.CreateBattleRoom(ctx, examID, mode, p1, p2, r1, r2)
}
```

The `matchCreator` function captures `pgPool` and `battleEngine` from `main()`. When called later (by the Matcher Engine), it still has access to those variables.

---

## 18. Anonymous Functions

```go
// Immediately-invoked anonymous function (IIFE pattern)
go func() {
    _ = e.repo.RecordAnswer(context.Background(), ...)
}()  // ← () invokes it immediately

// Anonymous function stored in a variable
matchCreator := func(ctx context.Context, ...) (*uuid.UUID, error) {
    // ...
}
```

---

## 19. Type Assertions

```go
// context value is stored as interface{}, retrieve as specific type
val, ok := ctx.Value(UserIDKey).(uuid.UUID)
//                               ^ This is a type assertion: "is this a uuid.UUID?"
// ok = false if the value is nil or a different type
```

---

## 20. Transactions in pgx

```go
tx, err := r.db.Begin(ctx)     // Start transaction
if err != nil { return err }
defer tx.Rollback(ctx)          // Safety net: rolls back if Commit never called

// Use tx.Exec / tx.QueryRow instead of r.db.Exec / r.db.QueryRow
_, err = tx.Exec(ctx, "INSERT INTO ...", ...)
if err != nil { return err }   // defer Rollback() will run

if err := tx.Commit(ctx); err != nil {
    return err                 // defer Rollback() will run (Commit failed)
}
// If we get here, Rollback() runs but is a no-op after Commit
return nil
```

---

## Concepts Summary Table

| Concept | Go Syntax | Used In |
|---|---|---|
| Package | `package auth` | Every file |
| Struct | `type UserRecord struct {...}` | All `dto.go`, `repository.go` |
| Interface | `type Service interface {...}` | All `service.go` |
| Method | `func (h *Handler) Login(...)` | All `handler.go` |
| Pointer | `*pgxpool.Pool`, `&Handler{}` | Everywhere |
| Error return | `return nil, err` | Everywhere |
| Goroutine | `go func() {...}()` | `main.go`, `engine.go`, `hub.go` |
| Channel | `make(chan EventEnvelope, 100)` | `websocket/hub.go` |
| Select | `select { case <-ch: ... }` | `hub.go`, `engine.go`, `matcher.go` |
| Mutex | `sync.RWMutex` | `engine.go`, `practice/service.go` |
| Defer | `defer tx.Rollback(ctx)` | All `repository.go` |
| Context | `context.WithValue(...)` | All service/repository functions |
| JSON tags | `` `json:"field_name"` `` | All `dto.go` |
| Closure | `func(...) { captured vars }` | `main.go` matchCreator |
| Type assertion | `val.(uuid.UUID)` | `middleware/auth.go` |

