# ExamArena — Matchmaking System & Redis Design

## 1. Golden Matchmaking Rule: Absolute Exam Isolation

**Under zero circumstances can aspirants of different exams be matched together.**
An aspirant preparing for **SSC CGL** must ONLY battle another aspirant preparing for **SSC CGL**.

Exam matching is verified on the backend from the authenticated user's authoritative `users.active_exam_id`. The client-provided exam ID is ignored to prevent client-side spoofing.

---

## 2. Redis Data Structures

Matchmaking is partitioned at the Redis key level by `exam_id`, ensuring algorithmic and physical isolation between different examinations.

### 1. Matchmaking Queue (Sorted Set)
- **Key Pattern**: `matchmaking:{exam_id}:{game_mode}:{language}`
  - Example: `matchmaking:c0018a14-38ea-4899-b1d5-b9b5fca58410:QUICK_DUEL:en`
- **Score**: Unix timestamp in milliseconds when user enqueued ($\text{ms}$). Enables strict FIFO fairness and expiry.
- **Member**: JSON payload containing player metadata:
  ```json
  {
    "user_id": "7f000001-8bf8-16cf-818b-f87c4a1b0001",
    "rating": 1240,
    "enqueued_at": 1772605200000
  }
  ```

### 2. User Active Queue Tracker (Hash)
- **Key Pattern**: `matchmaking:user:{user_id}`
- **TTL**: 120 seconds
- **Fields**:
  - `exam_id`: "c0018a14-38ea-4899-b1d5-b9b5fca58410"
  - `game_mode`: "QUICK_DUEL"
  - `language`: "en"
  - `queue_key`: "matchmaking:c0018a14-...:QUICK_DUEL:en"
  - `rating`: 1240
- **Purpose**: Rapid $O(1)$ duplicate queue prevention and atomic cancellation when switching exams.

### 3. Distributed Match Lock (String Key)
- **Key Pattern**: `lock:user:{user_id}`
- **TTL**: 5 seconds
- **Command**: `SET lock:user:{user_id} "locked" NX EX 5`
- **Purpose**: Guarantees a player cannot be matched simultaneously by two concurrent matchmaker workers.

---

## 3. Dynamic Rating Expansion Algorithm

Matchmaker workers run on a 500ms ticker for each active queue key.

### Expanding Elo Band Formula
$$\text{Tolerance}(t) = \min\left(\text{Tolerance}_{\max}, \; \text{BaseTolerance} + (\Delta t_{\text{seconds}} \times \text{ExpansionRate})\right)$$
- $\text{BaseTolerance} = 80 \text{ points}$
- $\text{ExpansionRate} = 15 \text{ points / second}$
- $\text{Tolerance}_{\max} = 400 \text{ points}$

```
  Wait Time (s) | Allowed Rating Diff (Δ Elo)
  ------------- | --------------------------
  0s            | ± 80 pts
  5s            | ± 155 pts
  10s           | ± 230 pts
  20s+          | ± 380-400 pts (capped)
```

### Match Execution Flow

```mermaid
flowchart TD
    Scan["Worker scans active queue key:\nmatchmaking:{exam_id}:{mode}:{lang}"]
    Fetch["ZREVRANGEBYSCORE: fetch all queued candidates"]
    Purge{"Any queued > 60s?"}
    Purge -- Yes --> Expire["ZREM from queue\nNotify client: MATCHMAKING_TIMEOUT"]
    Purge -- No --> MatchLoop["Iterate candidates (Oldest first)"]

    MatchLoop --> Calc["Calculate candidate's allowed Δ Elo based on wait time"]
    Calc --> FindOpponent["Find best opponent in same queue with closest Elo ≤ Δ Elo"]

    FindOpponent --> Found{"Match candidate found?"}
    Found -- No --> Next["Continue to next candidate"]
    Found -- Yes --> AcquireLock["Acquire distributed locks on both:\nSET lock:user:{u1} NX & SET lock:user:{u2} NX"]

    AcquireLock --> Locked{"Both locks acquired?"}
    Locked -- No --> Release["Release acquired lock & skip"]
    Locked -- Yes --> AtomicPop["Redis MULTI/EXEC:\nZREM u1 & u2 from queue\nHDEL matchmaking:user tracker"]

    AtomicPop --> CreateBattle["Create battle record in DB / Redis state\nSelect balanced questions for exam_id"]
    CreateBattle --> Notify["Publish 'battle_matched' via Redis Pub/Sub\nBoth WS instances deliver to mobile clients"]
```

---

## 4. Edge Cases & Safety Guardrails

### 1. User Changes Active Exam While Queued
If a user taps "Switch Exam" while queued:
1. `PATCH /users/me/active-exam` handler inspects `matchmaking:user:{user_id}`.
2. If found, it immediately deletes the member from the old exam's sorted set `ZREM {old_queue_key} {user_id}` and removes the tracking hash.
3. The user's active exam is updated safely with zero orphaned queue entries.

### 2. Mobile App Crashes or Disconnects While Queued
1. Queued entries have a strict 60-second client-side and server-side TTL.
2. If the user disconnects their WebSocket, a 10-second debounce timer cleans up their queue entry automatically.
3. If the worker encounters an unresponsive socket during match notification, the battle creation rolls back and the available peer is placed at the front of the queue.

### 3. Cross-Instance Pub/Sub Notification
Cloud Run instances are stateless. When Instance 1 matches Player A (on Instance 1) and Player B (on Instance 2):
1. Instance 1 writes to Redis Pub/Sub: `PUBLISH user:events:{player_b_id} '{"event":"battle_matched", ...}'`.
2. Instance 2 receives the Redis broadcast and immediately pushes the payload down Player B's active WebSocket connection.

