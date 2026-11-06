# 08 — Business Workflows

## Workflow 1: User Registration and First Login

```mermaid
flowchart TD
    A[User opens app] --> B[POST /auth/register]
    B --> C{Email valid?}
    C -- No --> D[400: VALIDATION_ERROR]
    C -- Yes --> E{Password >= 8 chars?}
    E -- No --> D
    E -- Yes --> F[Argon2id hash password]
    F --> G[BEGIN TRANSACTION]
    G --> H[INSERT INTO users]
    H --> I{Email unique?}
    I -- No --> J[409: USER_EXISTS]
    I -- Yes --> K[INSERT INTO user_xp total_xp=0 level=1]
    K --> L[COMMIT]
    L --> M[Generate 15-min JWT]
    M --> N[Generate 32-byte random refresh token]
    N --> O[SHA-256 hash → store in refresh_tokens]
    O --> P[Return AuthResponse with both tokens]
    P --> Q[Client stores tokens]
    Q --> R[PATCH /users/me/active-exam]
    R --> S[User selects JEE Main or other exam]
    S --> T[user_ratings row created with rating=1200]
    T --> U[User is ready to battle]
```

---

## Workflow 2: Matchmaking and Battle Start

```mermaid
sequenceDiagram
    participant P1 as Player 1
    participant API as REST API
    participant Redis as Redis Queue
    participant Matcher as Matcher Engine (background)
    participant Engine as Battle Engine
    participant P2 as Player 2
    participant WS as WebSocket Hub

    P1->>API: POST /matchmaking/join {game_mode: "QUICK_DUEL"}
    API->>Redis: Check if P1 already queued
    API->>Redis: ZADD matchmaking:{examID}:QUICK_DUEL:en (score=timestamp)
    API->>Redis: HSET matchmaking:user:{p1ID} {queue_key, rating, ...}
    API-->>P1: 200 {status: "QUEUED", ticket_id: "..."}

    P2->>API: POST /matchmaking/join
    API->>Redis: ZADD (same queue key)
    API-->>P2: 200 {status: "QUEUED"}

    loop Every 500ms
        Matcher->>Redis: ZRANGE queue 0 -1 (get all candidates)
        Matcher->>Matcher: Calculate Elo tolerance for each
        Matcher->>Matcher: Find best match within tolerance
        Matcher->>Redis: SETNX lock:user:{p1ID} (acquire lock)
        Matcher->>Redis: SETNX lock:user:{p2ID} (acquire lock)
        Matcher->>Redis: ZREM both from queue
        Matcher->>Engine: CreateBattleRoom(examID, mode, p1, p2, r1, r2)
        Engine->>PostgreSQL: BEGIN; INSERT battles; INSERT battle_questions; COMMIT
        Engine->>Redis: SET battle:{id}:reconnect:{p1ID} = token (10min TTL)
        Engine->>WS: BroadcastToBattle "battle_matched"
        Matcher->>Redis: HSET matchmaking:result:{p1ID} {battle_id, opponent_id}
        Matcher->>Redis: HSET matchmaking:result:{p2ID} {battle_id, opponent_id}
        Matcher->>Redis: DEL lock:user:{p1ID}, DEL lock:user:{p2ID}
    end

    P1->>API: GET /matchmaking/status (polling)
    API->>Redis: HGETALL matchmaking:result:{p1ID}
    API-->>P1: {status: "MATCHED", battle_id: "...", opponent_id: "..."}

    P1->>WS: Connect GET /ws?token=JWT
    P1->>WS: {"event_type": "join_battle", "battle_id": "..."}
    P2->>WS: Connect + join_battle

    P1->>WS: {"event_type": "player_ready"}
    P2->>WS: {"event_type": "player_ready"}

    Engine->>WS: Broadcast "battle_starting" {countdown_seconds: 3}
    Note over Engine: time.AfterFunc(3s)
    Engine->>WS: Broadcast "question_received" {question, options, deadline}
```

---

## Workflow 3: Live Battle (Per Question)

```mermaid
sequenceDiagram
    participant P1 as Player 1
    participant P2 as Player 2
    participant Engine as Battle Engine
    participant WS as WebSocket Hub
    participant DB as PostgreSQL

    Engine->>WS: Broadcast "question_received" Q1
    Note over Engine: Server timer set: 30s + 500ms buffer

    P1->>Engine: submit_answer {selected_option_id: "..."}
    Engine->>Engine: Check deadline (not expired)
    Engine->>Engine: Mark P1.HasAnsweredQ = true
    Engine->>WS: Broadcast "opponent_progress" to P2 (P1 has answered)

    P2->>Engine: submit_answer {selected_option_id: "..."}
    Engine->>Engine: Mark P2.HasAnsweredQ = true
    Engine->>Engine: Both answered! Cancel timer.

    Engine->>Engine: evaluateCurrentQuestion()
    Engine->>Engine: Score P1: correct? +100 base, +speed bonus
    Engine->>Engine: Score P2: correct? +100 base, +speed bonus

    Engine->>DB: INSERT battle_answers for P1 (async goroutine)
    Engine->>DB: INSERT battle_answers for P2 (async goroutine)

    Engine->>WS: Broadcast "question_result" {correct_option_id, explanation, p1_result, p2_result}

    Note over Engine: time.AfterFunc(3s) — result animation delay
    Engine->>Engine: deliverNextQuestion() → repeat for Q2...Q5

    Note over Engine: After Q5 (or Q10 for Classic)
    Engine->>Engine: completeBattle()
    Engine->>Engine: DetermineWinner() — 4-tier tiebreaking
    Engine->>Engine: CalculateEloRatings() — Elo formula with K=32

    Engine->>DB: BEGIN TRANSACTION
    DB->>DB: UPDATE battles SET status=COMPLETED, winner_id, scores
    DB->>DB: UPDATE user_ratings for P1 (rating + delta, wins/losses, win_streak)
    DB->>DB: UPDATE user_ratings for P2
    DB->>DB: UPDATE user_xp for P1 (+100/50/25 XP)
    DB->>DB: UPDATE user_xp for P2
    DB->>DB: COMMIT

    Engine->>WS: Broadcast "battle_completed" {winner_id, scores, rating_changes, xp_earned}
```

---

## Workflow 4: Friend Challenge

```mermaid
flowchart LR
    A["Player 1\nPOST /challenges/create"] --> B[Generate 6-char invite code e.g. 7A2F9B]
    B --> C[INSERT friend_challenges\nstatus=PENDING\nexpires in 15 min]
    C --> D[Share invite code via chat/message]

    D --> E["Player 2\nPOST /challenges/join\n{invite_code: '7A2F9B'}"]
    E --> F[BEGIN TRANSACTION]
    F --> G[SELECT...FOR UPDATE on challenge]
    G --> H{Challenge PENDING\nand not expired?}
    H -- No --> I[404: Challenge not found]
    H -- Yes --> J{Player 2's active_exam\n= challenge exam?}
    J -- No --> K[400: EXAM_MISMATCH]
    J -- Yes --> L[createMatch callback\nBattle Engine creates room]
    L --> M[UPDATE friend_challenges\nstatus=ACCEPTED\nbattle_id=new battle]
    M --> N[COMMIT]
    N --> O[SetMatchedBattle in Redis for both]
    O --> P[Return {status: MATCHED, battle_id}]
    P --> Q[Both players connect WebSocket\nand proceed like normal battle]
```

---

## Workflow 5: Practice Session

```mermaid
flowchart TD
    A[POST /practice/sessions\n{exam_id, subject_id?, topic_id?, question_count}] --> B[repo.CreateSession]
    B --> C[SELECT random questions from DB\nFOR exam + optional topic filter]
    C --> D[INSERT practice_sessions row]
    D --> E[Store question IDs in-memory\nsessionState map]
    E --> F[Return PracticeSessionDTO]

    F --> G[GET /practice/sessions/{id}/next]
    G --> H[Read from in-memory queue\nno DB call for ordering]
    H --> I[GetQuestionByID with includeCorrect=false\nstrip is_correct + explanation]
    I --> J[Return question with options\nbut NO correct answer shown]

    J --> K["POST /practice/sessions/{id}/submit\n{question_id, selected_option_id}"]
    K --> L[repo.VerifyAnswer\nSELECT is_correct FROM question_options WHERE id=$1]
    L --> M[repo.RecordAnswer\nINSERT practice_answers]
    M --> N[Increment in-memory currIndex]
    N --> O[Return {is_correct, correct_option_id, explanation}]

    O --> P{More questions?}
    P -- Yes --> G
    P -- No --> Q[POST /practice/sessions/{id}/complete]
    Q --> R[Delete from in-memory state]
    R --> S[UPDATE practice_sessions SET completed_at]
    S --> T[Return PracticeSummaryResponse\ntotal, correct, accuracy%]
```

---

## Workflow 6: User Analytics

A user can view their performance through two analytics endpoints:

### `/api/v1/analytics/me` — Overall Stats
Aggregates data from three tables:
- `user_ratings` → total battles, wins, losses, draws, win rate %
- `battle_answers` → total answered, correct count, avg response time (ms), accuracy %
- `user_xp` → total XP, current level

### `/api/v1/analytics/topics` — Topic Breakdown
Complex 4-table join:
```
battle_answers → question_topics → topics → subjects
```
Groups by topic, calculates accuracy per topic.
Flags a topic as `is_weak_topic = true` if accuracy < 50% with ≥ 3 answers.

---

## Scoring System Summary

### Per Question
| Event | Points |
|---|---|
| Correct answer (base) | +100 |
| Speed bonus (max, answered instantly) | +50 |
| Speed bonus (answered at halfway point) | +25 |
| Speed bonus (answered at last second) | ~0 |
| Wrong answer | 0 |
| No answer (timeout) | 0 |

**Formula:**
```
speed_bonus = MaxSpeedBonus × (1 - responseTime / totalDuration)
            = 50 × (1 - responseTimeMS / 30000)
```

### End of Battle XP
| Outcome | XP Earned |
|---|---|
| Win | +100 XP |
| Draw | +50 XP |
| Loss | +25 XP |

### Elo Rating Change
```
expectedA = 1 / (1 + 10^((RatingB - RatingA) / 400))
deltaA = K × (actualScoreA - expectedA)   [K = 32]
```

If a 1200-rated player beats another 1200-rated player:
- Expected = 0.5 (50% chance)
- Actual = 1.0 (win)
- Delta = 32 × (1.0 - 0.5) = **+16 rating**

If a 1200-rated player loses to a 1500-rated player:
- Expected ≈ 0.15 (only 15% expected to win)
- Actual = 0.0
- Delta = 32 × (0.0 - 0.15) ≈ **-5 rating** (small loss because they were expected to lose)

---

## Level Progression

```
current_level = 1 + floor(total_xp / 500)
```

| Level | XP Required |
|---|---|
| 1 | 0 — 499 |
| 2 | 500 — 999 |
| 3 | 1000 — 1499 |
| 10 | 4500 — 4999 |

A player reaching Level 10 has won approximately 45 battles.

