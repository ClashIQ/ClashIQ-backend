# 07 — API Documentation

## Standard Response Envelope

Every API response (success or error) is wrapped in this structure:

```json
// Success
{ "success": true, "data": { ... } }

// Success with pagination
{ "success": true, "data": [...], "meta": { "page": 1, "limit": 20, "total": 150, "total_pages": 8 } }

// Error
{ "success": false, "error": { "code": "INVALID_CREDENTIALS", "message": "invalid email or password" } }
```

---

## Complete API Endpoint Table

| Method | Endpoint | Handler | Purpose | Auth Required |
|---|---|---|---|---|
| GET | `/health` | inline | Server health check | ❌ |
| GET | `/ws` | `websocket.Handler.ServeWS` | WebSocket upgrade | ✅ (token in query param) |
| **Auth** | | | | |
| POST | `/api/v1/auth/register` | `auth.Handler.Register` | Create new user account | ❌ |
| POST | `/api/v1/auth/login` | `auth.Handler.Login` | Login + receive tokens | ❌ |
| POST | `/api/v1/auth/refresh` | `auth.Handler.Refresh` | Rotate refresh token | ❌ |
| POST | `/api/v1/auth/logout` | `auth.Handler.Logout` | Revoke refresh token | ❌ |
| **Users** | | | | |
| GET | `/api/v1/users/me` | `user.Handler.GetProfile` | Get own profile | ✅ |
| PATCH | `/api/v1/users/me` | `user.Handler.UpdateProfile` | Update name/avatar/language | ✅ |
| PATCH | `/api/v1/users/me/active-exam` | `user.Handler.SwitchActiveExam` | Switch target exam | ✅ |
| **Exams** | | | | |
| GET | `/api/v1/exams` | `exam.Handler.ListExams` | List all active exams | ❌ |
| GET | `/api/v1/exams/{id}` | `exam.Handler.GetExam` | Get single exam details | ❌ |
| POST | `/api/v1/exams` | `exam.Handler.CreateExam` | Create new exam | ❌ |
| **Questions** | | | | |
| POST | `/api/v1/questions` | `question.Handler.CreateQuestion` | Create single question | ❌ |
| GET | `/api/v1/questions/{id}` | `question.Handler.GetQuestion` | Get question by ID | ❌ |
| GET | `/api/v1/questions` | `question.Handler.ListQuestions` | List/filter questions | ❌ |
| POST | `/api/v1/questions/bulk-import` | `question.Handler.BulkImport` | Import questions from JSON | ❌ |
| PATCH | `/api/v1/questions/{id}/status` | `question.Handler.UpdateStatus` | DRAFT→PUBLISHED→ARCHIVED | ❌ |
| **Practice** | | | | |
| POST | `/api/v1/practice/sessions` | `practice.Handler.StartSession` | Start practice session | ✅ |
| GET | `/api/v1/practice/sessions/{id}/next` | `practice.Handler.GetNextQuestion` | Get next question | ✅ |
| POST | `/api/v1/practice/sessions/{id}/submit` | `practice.Handler.SubmitAnswer` | Submit an answer | ✅ |
| POST | `/api/v1/practice/sessions/{id}/complete` | `practice.Handler.CompleteSession` | End session | ✅ |
| **Matchmaking** | | | | |
| POST | `/api/v1/matchmaking/join` | `matchmaking.Handler.JoinQueue` | Join matchmaking queue | ✅ |
| DELETE | `/api/v1/matchmaking/cancel` | `matchmaking.Handler.CancelQueue` | Leave queue | ✅ |
| GET | `/api/v1/matchmaking/status` | `matchmaking.Handler.GetQueueStatus` | Poll queue status | ✅ |
| POST | `/api/v1/matchmaking/challenges/create` | `matchmaking.Handler.CreateChallenge` | Create friend challenge | ✅ |
| POST | `/api/v1/matchmaking/challenges/join` | `matchmaking.Handler.JoinChallenge` | Join via invite code | ✅ |
| **Battles** | | | | |
| GET | `/api/v1/battles/{id}` | `battle.Handler.GetBattle` | Get battle record | ✅ |
| GET | `/api/v1/battles/history` | `battle.Handler.GetBattleHistory` | Get user's battle history | ✅ |
| **Leaderboards** | | | | |
| GET | `/api/v1/leaderboards/global` | `leaderboard.Handler.GetGlobalLeaderboard` | Global XP rankings | ❌ |
| GET | `/api/v1/leaderboards/exams/{exam_id}` | `leaderboard.Handler.GetExamLeaderboard` | Exam Elo rankings | ❌ |
| **Analytics** | | | | |
| GET | `/api/v1/analytics/me` | `leaderboard.Handler.GetUserAnalytics` | Own stats summary | ✅ |
| GET | `/api/v1/analytics/topics` | `leaderboard.Handler.GetTopicAnalytics` | Topic accuracy breakdown | ✅ |

> [!NOTE]
> Question management endpoints (`/questions`, `/exams`) have no auth middleware applied. This means they are publicly accessible. This is a **security concern** (see Code Quality Review doc).

> [!NOTE]
> `/api/v1/challenges/*` is also mounted as an alias for `/api/v1/matchmaking/*` in `main.go`. Both paths reach the same handler.

---

## Detailed Endpoint Specifications

### POST `/api/v1/auth/register`

**Request Body:**
```json
{
  "name": "Rahul Sharma",
  "email": "rahul@example.com",
  "password": "mypassword123",
  "preferred_language": "en"
}
```

**Validation:**
- Email must contain `@` and be at least 5 characters
- Password must be at least 8 characters

**Response 201:**
```json
{
  "success": true,
  "data": {
    "user": {
      "id": "550e8400-...",
      "name": "Rahul Sharma",
      "email": "rahul@example.com",
      "active_exam_id": null,
      "avatar_url": null,
      "preferred_language": "en",
      "xp": 0,
      "level": 1
    },
    "tokens": {
      "access_token": "eyJ...",
      "refresh_token": "a3f9b2...",
      "expires_in": 900
    }
  }
}
```

**Errors:**
- `409 CONFLICT / USER_EXISTS` — email already registered
- `400 BAD_REQUEST / VALIDATION_ERROR` — weak password or invalid email

---

### POST `/api/v1/auth/login`

**Request Body:**
```json
{ "email": "rahul@example.com", "password": "mypassword123" }
```

**Response 200:** Same shape as register.

**Errors:**
- `401 UNAUTHORIZED / INVALID_CREDENTIALS` — wrong email or password (same error for both — prevents user enumeration)

---

### POST `/api/v1/auth/refresh`

**Request Body:**
```json
{ "refresh_token": "a3f9b2..." }
```

**Response 200:**
```json
{
  "access_token": "eyJ...(new)...",
  "refresh_token": "c8d2e1...(new, old is revoked)",
  "expires_in": 900
}
```

> [!IMPORTANT]
> **Token Rotation**: The old refresh token is permanently revoked when a new one is issued. If the old token is presented again, the system detects theft and revokes ALL tokens for that user.

---

### POST `/api/v1/matchmaking/join`

**Request Body:**
```json
{ "game_mode": "QUICK_DUEL" }
```

**Prerequisites:** User must have an `active_exam_id` set.

**Response 200:**
```json
{
  "ticket_id": "ticket-a1b2c3d4",
  "exam_id": "...",
  "game_mode": "QUICK_DUEL",
  "current_rating": 1200,
  "status": "QUEUED",
  "enqueued_at": "2026-11-05T14:30:00Z",
  "estimated_wait_seconds": 4
}
```

**Errors:**
- `400 NO_ACTIVE_EXAM` — user hasn't selected an exam
- `409 ALREADY_QUEUED` — user is already in queue

---

### GET `/api/v1/matchmaking/status`

**Response (waiting):** `{ "status": "QUEUED" }`

**Response (matched):**
```json
{
  "status": "MATCHED",
  "battle_id": "...",
  "opponent_id": "..."
}
```

**Response (not in queue):** `{ "status": "NOT_QUEUED" }`

The client should **poll this endpoint** after joining the queue until `status = "MATCHED"`, then connect to the WebSocket.

---

### POST `/api/v1/matchmaking/challenges/create`

**Request Body:**
```json
{ "game_mode": "QUICK_DUEL" }
```

**Response 201:**
```json
{
  "challenge_id": "...",
  "invite_code": "7A2F9B",
  "exam_id": "...",
  "game_mode": "QUICK_DUEL",
  "expires_at": "2026-11-05T14:45:00Z"
}
```

Share the `invite_code` with your friend. They must have the same `active_exam_id`.

---

### POST `/api/v1/matchmaking/challenges/join`

**Request Body:**
```json
{ "invite_code": "7A2F9B" }
```

**Response 200:**
```json
{ "status": "MATCHED", "battle_id": "..." }
```

---

### GET `/api/v1/battles/history`

**Query Parameters:** `?limit=20&offset=0`

**Response 200:**
```json
[
  {
    "id": "...",
    "exam_name": "JEE Main 2024",
    "game_mode": "QUICK_DUEL",
    "opponent_name": "Priya Singh",
    "opponent_avatar": null,
    "your_score": 350.0,
    "their_score": 275.0,
    "result": "WIN",
    "created_at": "2026-11-05T10:00:00Z"
  }
]
```

---

## WebSocket Protocol

### Connection
```
GET /ws?token=<JWT_access_token>
Upgrade: websocket
```

The JWT is passed as a **query parameter** (not Authorization header) because WebSocket upgrade requests cannot have custom headers in browser environments.

### Client → Server Messages

```json
// 1. Join a battle room (after getting battle_id from matchmaking)
{ "event_type": "join_battle", "battle_id": "uuid", "payload": {} }

// 2. Signal readiness
{ "event_type": "player_ready", "battle_id": "uuid", "payload": {} }

// 3. Submit an answer
{
  "event_type": "submit_answer",
  "battle_id": "uuid",
  "payload": {
    "question_id": "uuid",
    "selected_option_id": "uuid",   // For MCQ
    "selected_value": null           // For NUMERICAL (use this instead)
  }
}

// 4. Heartbeat (keep connection alive)
{ "event_type": "heartbeat", "battle_id": "uuid", "payload": {} }
```

### Server → Client Events

```json
// Acknowledgements
{ "event_type": "joined_battle", "battle_id": "uuid", "timestamp": "..." }
{ "event_type": "answer_acknowledged", "battle_id": "uuid", "timestamp": "..." }
{ "event_type": "heartbeat_ack", "battle_id": "uuid", "timestamp": "..." }

// Battle flow events (from Battle Engine via Hub)
{ "event_type": "battle_matched", "battle_id": "...", "payload": { "p1_id": "...", "p2_id": "...", ... } }
{ "event_type": "battle_starting", "battle_id": "...", "payload": { "countdown_seconds": 3, "total_questions": 5 } }
{ "event_type": "question_received", "battle_id": "...", "payload": { "id": "...", "question_text": "...", "options": [...], "deadline": "..." } }
{ "event_type": "opponent_progress", "battle_id": "...", "payload": { "opponent_answered": true } }
{ "event_type": "question_result", "battle_id": "...", "payload": { "correct_option_id": "...", "explanation": "...", "p1_result": {...}, "p2_result": {...} } }
{ "event_type": "battle_completed", "battle_id": "...", "payload": { "winner_id": "...", "p1_final_score": 350, "p1_rating_change": +18, ... } }
```

---

## Health Check

```
GET /health
```

```json
{
  "status": "ok",
  "timestamp": "2026-11-05T14:30:00Z",
  "environment": "development",
  "database": true,
  "redis": true
}
```

