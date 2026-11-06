# 09 — Authentication & Security

## Overview

ExamArena implements a **dual-token JWT authentication system** with Argon2id password hashing. This section explains every security mechanism that actually exists in the code.

---

## 1. Password Hashing — Argon2id

**File:** [`pkg/hash/argon2.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/pkg/hash/argon2.go)

Argon2id is the **winner of the Password Hashing Competition (2015)** and is recommended by OWASP as the strongest password hashing algorithm available.

### Parameters Used
```go
var DefaultParams = &Params{
    Memory:      64 * 1024,  // 64 MB RAM required per hash
    Iterations:  3,           // 3 passes
    Parallelism: 4,           // Use 4 CPU threads
    SaltLength:  16,          // 16-byte random salt
    KeyLength:   32,          // 32-byte output hash
}
```

### Encoded Format
The hash is stored as a PHC string in the database:
```
$argon2id$v=19$m=65536,t=3,p=4$<base64-salt>$<base64-hash>
```

### Comparison — Timing-Safe
```go
// pkg/hash/argon2.go
if subtle.ConstantTimeCompare(expectedHash, computedHash) == 1 {
    return true, nil
}
```
`crypto/subtle.ConstantTimeCompare` prevents **timing attacks** — an attacker cannot determine if a password is "close" to correct by measuring response time.

### Why This Matters
If an attacker steals your database, they cannot reverse Argon2id hashes efficiently. The 64MB memory requirement makes GPU-based cracking impractical.

---

## 2. JWT (JSON Web Token) — Access Tokens

**File:** [`pkg/jwt/jwt.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/pkg/jwt/jwt.go)

### Algorithm
**HS256** (HMAC-SHA256) — symmetric signing with a shared secret.

### Access Token Claims
```go
type Claims struct {
    UserID uuid.UUID `json:"user_id"`
    Email  string    `json:"email"`
    jwt.RegisteredClaims  // exp, iat, nbf, iss, sub
}
```

### Token Lifetime
| Token Type | Expiry |
|---|---|
| Access Token | 15 minutes |
| Refresh Token | 7 days |

### Validation Logic
```go
// When validating, the library checks:
// 1. Signature is valid (using the secret key)
// 2. Token is not expired (exp claim)
// 3. Token is not "before valid" (nbf claim)
// 4. Signing method is exactly HS256 (prevents "alg:none" attack)
if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
    return nil, ErrInvalidToken
}
```

> [!IMPORTANT]
> The `alg:none` attack is a known JWT vulnerability where an attacker modifies the header to use no signing algorithm. This check explicitly prevents it.

---

## 3. Refresh Token System

**File:** [`internal/auth/repository.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/auth/repository.go)

### How Refresh Tokens Work

Refresh tokens are **opaque random strings** (not JWTs). They are never stored in plaintext.

```
Client receives:  "a3f9b2c8d1e4f5a6..."  (64-char hex = 256 bits of entropy)
Database stores:  SHA-256(token)         (token_hash column)
```

### Token Rotation (Security Feature)
Every time a refresh token is used, it is **invalidated and replaced**:
```
Client: POST /auth/refresh {refresh_token: "OLD_TOKEN"}
Server: 1. Validate OLD_TOKEN (check hash, expiry, not revoked)
        2. Revoke OLD_TOKEN (set revoked_at = now())
        3. Issue NEW_ACCESS_TOKEN
        4. Issue NEW_REFRESH_TOKEN
        5. Store SHA-256(NEW_REFRESH_TOKEN)
Client: Store NEW_ACCESS_TOKEN and NEW_REFRESH_TOKEN
```

### Token Theft Detection
```go
// internal/auth/repository.go — ValidateAndRevokeRefreshToken()
if revokedAt != nil {
    // Token already revoked! Someone is replaying a used token.
    // This means either token theft or concurrent requests.
    // Revoke ALL tokens for this user as a safety measure.
    _, _ = tx.Exec(ctx, "UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1", userID)
    _ = tx.Commit(ctx)
    return uuid.Nil, ErrTokenNotFound
}
```

If an attacker steals and uses a refresh token before the legitimate user does, the legitimate user's next refresh attempt will trigger this detection, forcing a full logout.

### Pessimistic Locking
The refresh token lookup uses `SELECT ... FOR UPDATE`:
```sql
SELECT id, user_id, expires_at, revoked_at
FROM refresh_tokens
WHERE token_hash = $1
FOR UPDATE
```
This prevents two concurrent refresh requests from both succeeding with the same token (race condition).

---

## 4. Auth Middleware

**File:** [`internal/middleware/auth.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/internal/middleware/auth.go)

### How It Works
```
Request arrives with:
  Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...

Middleware:
  1. Extract "Bearer <token>" from Authorization header
  2. Validate JWT (signature, expiry, algorithm)
  3. If invalid → 401 UNAUTHORIZED (request stops here)
  4. If valid → inject userID + email into request context
  5. Call next handler
```

### Context Injection
```go
ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
ctx = context.WithValue(ctx, UserEmailKey, claims.Email)
next.ServeHTTP(w, r.WithContext(ctx))
```

Handlers retrieve the user identity:
```go
userID, ok := middleware.GetUserID(r.Context())
```

This eliminates the need for handlers to parse or validate tokens — they simply trust the context values set by middleware.

### WebSocket Auth
WebSocket connections use a **query parameter** instead of Authorization header:
```
GET /ws?token=<JWT_access_token>
```
This is validated in `websocket.Handler.ServeWS()` before the HTTP→WebSocket upgrade.

---

## 5. CORS Configuration

**File:** [`cmd/api/main.go`](file:///c:/Users/chann/Projects/Exam-Arena/backend/cmd/api/main.go)

```go
cors.Handler(cors.Options{
    AllowedOrigins:   []string{"*"},        // ⚠️ ALL origins allowed
    AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
    AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
    AllowCredentials: true,
    MaxAge:           300,
})
```

> [!CAUTION]
> `AllowedOrigins: ["*"]` with `AllowCredentials: true` is a **CORS misconfiguration**. Browsers block credentials with wildcard origins per the CORS spec, but some frameworks/clients may still be affected. For production, this should be restricted to your specific frontend domain(s).

---

## 6. Input Validation

| Validation | Where | Type |
|---|---|---|
| Email format | `auth.authService.Register()` | String contains "@", length ≥ 5 |
| Password length | `auth.authService.Register()` | len ≥ 8 |
| UUID parsing | All handlers that take ID path params | `uuid.Parse()` |
| JSON decoding | All handlers | `json.NewDecoder().Decode()` |
| Game mode default | `matchmaking.Service.JoinQueue()` | Defaults to "QUICK_DUEL" if empty |

> [!WARNING]
> **Missing input validation**: The email validation is very basic — it only checks for `@` and minimum length. It does not validate the full email format. No library-based validation (like `go-playground/validator`) is used. Rich server-side validation is a gap.

---

## 7. SQL Injection Prevention

**All SQL queries use parameterized queries exclusively:**
```go
// ✅ Safe — $1 is a parameter, never string-concatenated
err = r.db.QueryRow(ctx, "SELECT id FROM users WHERE email = $1", email).Scan(&user.ID)

// ❌ This pattern is NOT present in the codebase
query := "SELECT * FROM users WHERE email = '" + email + "'"  // Unsafe — not used
```

The pgx driver's parameterized query system prevents SQL injection at the protocol level.

**Exception:** The bulk import in `question/repository.go` builds dynamic SQL with `strings.Builder` and `fmt.Fprintf`, but all VALUES use `$N` parameters — the SQL structure is built in Go but values are always parameterized. ✅ Safe.

---

## 8. Secrets Management

| Secret | Stored Where | Risk |
|---|---|---|
| `JWT_SECRET` | `.env` file + Cloud Run env vars | ⚠️ Default value is weak in `config.go` |
| `DATABASE_URL` | `.env` file (contains password) | High — never commit `.env` |
| `REDIS_URL` | `.env` file (contains password) | High |

> [!CAUTION]
> The `.env` file contains actual production credentials (Supabase URL, Upstash Redis URL). This file is in the project directory. While it's listed in `.gitignore`, **committing it accidentally would expose production credentials**.

> [!CAUTION]
> The default `JWT_SECRET` in `config.go` is `"super-secret-examarena-key-change-in-production-12345"`. If the env var is not set, this weak secret is used. Any JWT signed with this key could be forged.

---

## 9. Missing Security Mechanisms

The following security features are NOT currently implemented:

| Feature | Status | Risk |
|---|---|---|
| Rate limiting on auth endpoints | ❌ Missing | Brute-force login attacks |
| Email verification | ❌ Missing | Fake accounts with any email |
| Admin authentication API | ❌ Missing | Admin tables exist but no API |
| Role-based access control (RBAC) | ❌ Missing | No admin-only routes |
| Request size limits | ❌ Missing | Potential large payload attacks |
| HTTPS enforcement middleware | ⚠️ Handled by Cloud Run | OK in production, not enforced in dev |
| Refresh token cleanup job | ❌ Missing | Expired tokens accumulate in DB |
| CORS restricted to known origins | ❌ Wildcard | See CORS section above |
| Structured audit logging | ❌ Missing | `audit_logs` table exists but unused |
| XP transactions ledger writes | ❌ Missing | `xp_transactions` table exists but unused |

---

## Security Architecture Summary

```mermaid
flowchart TD
    A[Client Request] --> B{Has Bearer token?}
    B -- No --> C[401 UNAUTHORIZED]
    B -- Yes --> D[JWT Validation]
    D --> E{Signature valid\nand not expired?}
    E -- No --> F[401 INVALID_TOKEN]
    E -- Yes --> G[Inject UserID into context]
    G --> H[Handler processes request]
    H --> I{Needs DB?}
    I -- Yes --> J[pgx parameterized query]
    J --> K[PostgreSQL — no SQL injection possible]
    I -- No --> L[In-memory / Redis operation]

    M[Login Flow] --> N[Argon2id comparison\ntiming-safe]
    N --> O{Match?}
    O -- Yes --> P[Issue JWT + refresh token]
    P --> Q[Store SHA-256 hash in DB\nnever store plaintext]
    O -- No --> R[401 same error message\nprevents user enumeration]
```

