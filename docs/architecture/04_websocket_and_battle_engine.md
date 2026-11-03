# ExamArena — WebSocket Architecture & Battle Engine

## 1. WebSocket Protocol & Event Envelope

Real-time battle communication is conducted over secure WebSockets.
- **Endpoint**: `wss://api.examarena.com/ws`
- **Authentication**: JWT token sent as query parameter (`/ws?token=<jwt>`) or during initial connection handshake.

### Standardized Event Envelope
Every message exchanged across the WebSocket wire (both client-to-server and server-to-client) uses an envelope:

```json
{
  "event_id": "9d1bfa3c-6b3a-449e-b2d3-f09418a0e882",
  "event_type": "submit_answer",
  "battle_id": "8b321a44-8850-4822-a521-b452817491bb",
  "sequence_number": 4,
  "timestamp": "2026-11-03T06:15:30.120Z",
  "payload": { ... }
}
```

---

## 2. Event Catalog

### Client $\to$ Server Events

| Event Type | Payload Attributes | Purpose & Client Action |
|---|---|---|
| `join_battle` | `battle_id`, `reconnect_token?` | Player connects to battle instance after being matched. |
| `player_ready` | `battle_id` | Player signals ready on the VS screen. |
| `submit_answer` | `battle_id`, `question_id`, `selected_option_id`, `client_timestamp` | Submits choice. Server checks deadline and calculates score. |
| `request_sync` | `battle_id` | Requests full state sync if out-of-order sequence detected or reconnecting. |
| `leave_battle` | `battle_id` | Voluntary forfeit. Automatically marks forfeit as loss. |
| `heartbeat` | `client_time` | Sent every 15s to keep Cloud Run connection alive and measure ping. |

### Server $\to$ Client Events

| Event Type | Payload Highlights | Expected Mobile Behavior |
|---|---|---|
| `battle_matched` | `battle_id`, `opponent: {name, avatar, rating}`, `game_mode`, `exam_name` | Navigate from matchmaking radar to Battle Arena. |
| `battle_starting` | `countdown_seconds: 3`, `starts_at` | Render 3-2-1 countdown animation. |
| `question_received` | `question: {id, text, options: [{id, label, text}], sequence_number, duration_seconds, marks, deadline}` | **Never includes `is_correct`**. Starts local visual countdown bar. |
| `answer_acknowledged` | `question_id`, `received: true`, `latency_ms` | Shows answer locked UI state. |
| `opponent_progress` | `opponent_answered: true`, `response_time_ms` | Shows opponent has answered without revealing choice. |
| `question_result` | `question_id`, `your_result: {is_correct, score, bonus}`, `correct_option_id`, `explanation`, `opponent_result: {is_correct, score}` | Displays green/red highlights and updated scoreboard. |
| `battle_completed` | `winner_id`, `final_scores: {you, opponent}`, `rating_change`, `new_rating`, `xp_earned` | Transition to Victory/Defeat screen. |
| `reconnect_state` | Full battle snapshot (current question, remaining ms, scores, completed questions) | Rehydrates UI after network glitch. |

---

## 3. Battle Lifecycle & State Machine

The server maintains absolute authority over the battle state. Invalid transitions are strictly rejected.

```mermaid
stateDiagram-v2
    [*] --> WAITING: User Enqueues
    WAITING --> CANCELLED: User Cancels
    WAITING --> EXPIRED: 60s Queue Timeout
    WAITING --> MATCHED: Opponent Matched

    MATCHED --> READY: Both Sockets Connect
    MATCHED --> EXPIRED: 15s Handshake Timeout

    READY --> STARTING: 3s Countdown Triggered
    STARTING --> IN_PROGRESS: Q1 Delivered

    state IN_PROGRESS {
        [*] --> DeliveringQuestion
        DeliveringQuestion --> AwaitingAnswers: Deadline Set
        AwaitingAnswers --> Evaluating: Answers In or Deadline Hit
        Evaluating --> ShowingResult: Broadcast Q Result
        ShowingResult --> DeliveringQuestion: More Questions Exist
        ShowingResult --> [*]: All Questions Finished
    }

    IN_PROGRESS --> COMPLETED: Final Question Evaluated
    IN_PROGRESS --> ABORTED: Opponent Disconnects > Grace Period

    COMPLETED --> RESULT_PUBLISHED: Elo & XP Persisted to DB
    RESULT_PUBLISHED --> [*]
    ABORTED --> [*]
    CANCELLED --> [*]
    EXPIRED --> [*]
```

---

## 4. Authoritative Battle Engine Rules

### 1. Anti-Cheat Answer Masking
Under no circumstances does `question_received` transmit the correct option ID. Correct options and explanations are revealed only in `question_result` after both players submit or the deadline expires.

### 2. Server-Enforced Deadlines
When delivering question $k$:
$$\text{deadline} = \text{server\_now}() + \text{duration\_seconds} + \text{grace\_margin (500ms)}$$
Any `submit_answer` packet received where $\text{server\_received\_time} > \text{deadline}$ is recorded as `is_correct = false`, `score = 0`.

### 3. Configurable Scoring & Speed Bonus
To prevent speed from overriding accuracy, points are weighted:
- **Base Score (Accuracy)**: Correct = $+100$ pts, Incorrect = $0$ pts.
- **Speed Bonus (Decaying)**:
  $$\text{SpeedBonus} = \max\left(0, \; 50 \times \left(1 - \frac{\text{response\_time\_ms}}{\text{duration\_seconds} \times 1000}\right)\right)$$
  - Maximum speed bonus: $+50$ pts (if answered within 100ms).
  - Incorrect answers receive $0$ speed bonus.

### 4. Deterministic Tie-Breaking
1. Total points (Base + Speed).
2. Most correct answers.
3. Lowest cumulative response time.
4. Draw (equal Elo adjustment).

### 5. Reconnection & Disconnect Handling
1. Upon match creation, a unique `reconnect_token` (UUIDv4) is generated per player and cached in Redis (`battle:{id}:reconnect:{user_id}`) with TTL = 10 minutes.
2. If WebSocket drops:
   - Server marks player as `DISCONNECTED`, starts a 15-second grace countdown, and emits `opponent_disconnected` to the peer.
   - If player reconnects within grace period: sends `join_battle` with `reconnect_token`. Server validates token, resumes session, and broadcasts `reconnect_state`.
   - If grace period expires: disconnected player forfeits; remaining player is awarded the win.

