# 05 — Database Design

## Overview

ExamArena uses **PostgreSQL** (hosted on Supabase) as its primary data store. The schema consists of **25 tables**, **8 ENUM types**, multiple indexes, and auto-update triggers.

---

## Connection & Pooling

### How the App Connects

The app uses **pgx v5** with `pgxpool` — a high-performance connection pool.

```go
// pkg/database/postgres.go
pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
```

| Setting | Value | Why |
|---|---|---|
| `MaxConns` | 25 | Maximum concurrent DB connections |
| `MinConns` | 5 | Minimum idle connections (avoids cold starts) |
| `MaxConnLifetime` | 30 minutes | Recycles connections to avoid stale TCP issues |
| `MaxConnIdleTime` | 5 minutes | Closes idle connections to free DB resources |

### Connection String Priority
The app first tries `DATABASE_URL` (a full Supabase connection string). If empty, it builds one from individual `DB_HOST/PORT/USER/PASSWORD/NAME` variables.

---

## ENUM Types (8 defined)

| ENUM Name | Values | Used By |
|---|---|---|
| `exam_status` | ACTIVE, INACTIVE | `exams.status` |
| `question_type` | MCQ_SINGLE, MCQ_MULTIPLE, NUMERICAL, TRUE_FALSE | `questions.question_type` |
| `difficulty_level` | EASY, MEDIUM, HARD | `questions.difficulty` |
| `question_status` | DRAFT, PUBLISHED, ARCHIVED | `questions.status` |
| `game_mode` | QUICK_DUEL, CLASSIC_DUEL, FRIEND_CHALLENGE | `battles.game_mode` |
| `battle_status` | WAITING, MATCHED, READY, STARTING, IN_PROGRESS, COMPLETED, RESULT_PUBLISHED, CANCELLED, EXPIRED, ABORTED | `battles.status` |
| `xp_source` | BATTLE_WIN, BATTLE_LOSS, BATTLE_DRAW, PRACTICE, STREAK_BONUS, DAILY_BONUS | `xp_transactions.source` |
| `admin_role` | SUPER_ADMIN, ADMIN, MODERATOR | `admin_users.role` |
| `challenge_status` | PENDING, ACCEPTED, EXPIRED, CANCELLED | `friend_challenges.status` |

> [!NOTE]
> PostgreSQL ENUMs are stored as integers internally but displayed as strings. They are enforced at the DB level — inserting an invalid value raises an error without any application-level validation.

---

## Table Catalog

### 1. `exams`
Top-level competitive exam (e.g., "JEE Main 2024", "NEET").

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | `gen_random_uuid()` |
| `name` | VARCHAR(255) | Display name |
| `category` | VARCHAR(100) | "Engineering", "Medical", etc. |
| `description` | TEXT | |
| `status` | exam_status | DEFAULT 'ACTIVE' |
| `created_at`, `updated_at` | TIMESTAMPTZ | Auto-updated by trigger |

**Indexes:** `idx_exams_status`, `idx_exams_category`

---

### 2. `users`
Application end-users (players).

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `name` | VARCHAR(150) | |
| `email` | VARCHAR(320) | UNIQUE constraint |
| `password_hash` | VARCHAR(255) | Argon2id encoded string |
| `active_exam_id` | UUID FK → exams | NULL if none selected; ON DELETE SET NULL |
| `avatar_url` | TEXT | Optional profile picture URL |
| `preferred_language` | VARCHAR(10) | BCP-47 (e.g. "en", "hi") |
| `xp` | INTEGER | Denormalized from user_xp; DEFAULT 0 |
| `level` | INTEGER | Denormalized; DEFAULT 1 |

**Indexes:** `idx_users_active_exam`, `idx_users_xp DESC` (leaderboard queries)
**Constraint:** `uq_users_email`

> [!NOTE]
> `xp` and `level` are denormalized copies from `user_xp`. The authoritative source of XP is `user_xp.total_xp`. This duplication was likely added for fast profile reads without a join.

---

### 3. `subjects`
Academic subjects (Physics, Chemistry, Mathematics, etc.)

| Column | Type |
|---|---|
| `id` | UUID PK |
| `name` | VARCHAR(255) |
| `description` | TEXT |
| `created_at` | TIMESTAMPTZ |

---

### 4. `topics`
Fine-grained topics within a subject (e.g., "Kinematics" under "Physics").

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `subject_id` | UUID FK → subjects | ON DELETE CASCADE |
| `name` | VARCHAR(255) | |

**Index:** `idx_topics_subject`

---

### 5. `exam_sections`
Ordered sections within an exam (e.g., "Section A - MCQ", "Section B - Numerical").

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `exam_id` | UUID FK → exams | ON DELETE CASCADE |
| `name` | VARCHAR(255) | |
| `sort_order` | INTEGER | DEFAULT 0 |

**Unique Index:** `uq_exam_sections_order` on `(exam_id, sort_order)` — no two sections can have the same position.

---

### 6. `exam_subjects` (Many-to-Many)
Maps which subjects belong to which exams.

| Column | Type |
|---|---|
| `exam_id` | UUID FK → exams |
| `subject_id` | UUID FK → subjects |

**Primary Key:** `(exam_id, subject_id)` — composite, prevents duplicates.

---

### 7. `questions`
Central question bank shared across all exams.

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `question_text` | TEXT | The actual question |
| `question_type` | question_type ENUM | MCQ_SINGLE, NUMERICAL, etc. |
| `difficulty` | difficulty_level ENUM | EASY / MEDIUM / HARD |
| `explanation` | TEXT | Shown after answer submitted |
| `language` | VARCHAR(10) | Base language (default: 'en') |
| `status` | question_status | DRAFT → PUBLISHED → ARCHIVED |
| `version` | INTEGER | Optimistic concurrency control |
| `created_by` | UUID FK → users | ON DELETE SET NULL |

**Indexes:** status, type, difficulty, `(status, question_type, difficulty)` composite

---

### 8. `question_options`
Answer choices for MCQ and TRUE_FALSE questions.

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `question_id` | UUID FK → questions | ON DELETE CASCADE |
| `option_text` | TEXT | The answer text |
| `option_label` | VARCHAR(5) | A, B, C, D |
| `is_correct` | BOOLEAN | DEFAULT FALSE |
| `sort_order` | INTEGER | Display order |

**Partial Index:** `idx_question_options_correct WHERE is_correct = TRUE` — fast scoring lookup

---

### 9. `question_topics` (Many-to-Many)
Tags each question with one or more topics.

**Primary Key:** `(question_id, topic_id)`

---

### 10. `exam_questions` (Junction Table)
Links questions to exams with per-exam scoring rules.

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `exam_id` | UUID FK → exams | ON DELETE CASCADE |
| `question_id` | UUID FK → questions | ON DELETE **RESTRICT** (can't delete question in use) |
| `section_id` | UUID FK → exam_sections | ON DELETE SET NULL |
| `marks` | DECIMAL(5,2) | Per-exam marks (default 4.00) |
| `negative_marks` | DECIMAL(5,2) | Per-exam negative marks (default 1.00) |
| `source_year` | VARCHAR(10) | "2024", "2023-S1" |

**Unique:** `(exam_id, question_id)` — same question can't appear twice in same exam.

---

### 11. `battles`
Core real-time duel entity.

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `exam_id` | UUID FK → exams | ON DELETE RESTRICT |
| `game_mode` | game_mode ENUM | QUICK_DUEL / CLASSIC_DUEL / FRIEND_CHALLENGE |
| `status` | battle_status ENUM | Full state machine |
| `player_one_id` | UUID FK → users | ON DELETE RESTRICT |
| `player_two_id` | UUID FK → users | NULL while WAITING |
| `winner_id` | UUID FK → users | NULL = draw; ON DELETE SET NULL |
| `player_one_score` | DECIMAL(7,2) | Nullable until COMPLETED |
| `player_two_score` | DECIMAL(7,2) | Nullable until COMPLETED |
| `config` | JSONB | Flexible game configuration |
| `started_at`, `completed_at` | TIMESTAMPTZ | Timeline tracking |

**Indexes:** Matchmaking composite `(exam_id, status, game_mode) WHERE status='WAITING'`, player history indexes.

---

### 12. `battle_questions`
Ordered set of questions selected for a specific battle.

| Column | Type | Notes |
|---|---|---|
| `battle_id` | UUID FK → battles | ON DELETE CASCADE |
| `question_id` | UUID FK → questions | ON DELETE RESTRICT |
| `sequence_number` | INTEGER | 1-based display order |
| `duration_seconds` | INTEGER | Per-question time limit (DEFAULT 30) |
| `marks` | DECIMAL(5,2) | DEFAULT 4.00 |

**Unique:** `(battle_id, question_id)` and `(battle_id, sequence_number)`

---

### 13. `battle_answers`
Each player's response to each question in a battle.

| Column | Type | Notes |
|---|---|---|
| `battle_id` | UUID FK → battles | ON DELETE CASCADE |
| `question_id` | UUID FK → questions | ON DELETE RESTRICT |
| `user_id` | UUID FK → users | ON DELETE RESTRICT |
| `selected_option_id` | UUID FK → question_options | ON DELETE SET NULL |
| `selected_value` | TEXT | For NUMERICAL answers |
| `is_correct` | BOOLEAN | Pre-computed |
| `response_time_ms` | INTEGER | Milliseconds to answer |
| `score` | DECIMAL(5,2) | Marks awarded |
| `bonus_score` | DECIMAL(5,2) | Speed bonus |

**Unique:** `(battle_id, question_id, user_id)` — prevents double submission. The repo uses `ON CONFLICT DO NOTHING`.

---

### 14. `user_ratings`
Elo-style rating per user per exam. One row per (user, exam) pair.

| Column | Type | Notes |
|---|---|---|
| `user_id` | UUID FK → users | ON DELETE CASCADE |
| `exam_id` | UUID FK → exams | ON DELETE CASCADE |
| `rating` | INTEGER | DEFAULT 1200 |
| `total_battles` | INTEGER | |
| `wins`, `losses`, `draws` | INTEGER | |
| `win_streak` | INTEGER | Current streak |
| `best_win_streak` | INTEGER | All-time best |

**Unique:** `(user_id, exam_id)`
**Index:** `(exam_id, rating DESC)` — leaderboard queries

---

### 15. `user_xp`
Aggregate XP tracker. One row per user.

| Column | Type | Notes |
|---|---|---|
| `user_id` | UUID FK → users | ON DELETE CASCADE |
| `total_xp` | BIGINT | Cumulative XP |
| `current_level` | INTEGER | `1 + floor(total_xp / 500)` |

**Unique:** `(user_id)`

> [!NOTE]
> Level formula: `current_level = 1 + CAST((total_xp) / 500 AS INTEGER)`. So every 500 XP = 1 level.

---

### 16. `xp_transactions`
Append-only ledger of all XP changes.

| Column | Type | Notes |
|---|---|---|
| `user_id` | UUID FK → users | ON DELETE CASCADE |
| `amount` | INTEGER | Can be negative |
| `source` | xp_source ENUM | BATTLE_WIN, PRACTICE, etc. |
| `reference_id` | UUID | Polymorphic FK to causal entity |

> [!NOTE]
> `xp_transactions` is defined in the schema but **not yet written to in the application code**. Only `user_xp` is updated. This table is designed for future auditing.

---

### 17. `rating_history`
Immutable log of every Elo change.

| Column | Type |
|---|---|
| `user_id`, `exam_id` | UUID FKs |
| `old_rating`, `new_rating` | INTEGER |
| `battle_id` | UUID FK → battles |

> [!NOTE]
> `rating_history` is defined in the schema but **not yet written to** in application code.

---

### 18. `refresh_tokens`
JWT refresh token store.

| Column | Type | Notes |
|---|---|---|
| `user_id` | UUID FK → users | ON DELETE CASCADE |
| `token_hash` | VARCHAR(512) | SHA-256 of the actual token |
| `expires_at` | TIMESTAMPTZ | |
| `revoked_at` | TIMESTAMPTZ | NULL = active |

**Index:** `idx_refresh_tokens_expiry WHERE revoked_at IS NULL` — partial index for cleanup

---

### 19. `friend_challenges`
Invite-code-based challenge system.

| Column | Type | Notes |
|---|---|---|
| `challenger_id` | UUID FK → users | ON DELETE CASCADE |
| `challenged_id` | UUID FK → users | NULL for open invite links |
| `invite_code` | VARCHAR(20) | 6-char uppercase hex (UNIQUE) |
| `status` | challenge_status | PENDING / ACCEPTED / EXPIRED / CANCELLED |
| `expires_at` | TIMESTAMPTZ | 15 minutes from creation |
| `battle_id` | UUID FK → battles | Set when accepted |

---

### 20. `practice_sessions`
Solo practice mode tracking.

| Column | Type | Notes |
|---|---|---|
| `user_id` | UUID FK → users | ON DELETE CASCADE |
| `exam_id` | UUID FK → exams | |
| `subject_id`, `topic_id` | UUID FKs (nullable) | Optional scope |
| `total_questions`, `correct_answers` | INTEGER | Running counts |
| `completed_at` | TIMESTAMPTZ | NULL = in progress |

---

### 21. `practice_answers`
Individual answers in a practice session.

---

### 22. `admin_users`
Separate admin table (security isolation from player users).

---

### 23. `audit_logs`
Append-only admin action log.

---

### 24. `question_translations`
i18n for question text. Base language in `questions`, translations here.

---

### 25. `question_option_translations`
i18n for answer options.

---

## Transactions Used in the Application

| Operation | Transactional? | Tables Touched |
|---|---|---|
| User registration | ✅ Yes | `users` + `user_xp` |
| Token refresh/revoke | ✅ Yes | `refresh_tokens` (FOR UPDATE) |
| Create question | ✅ Yes | `questions` + `question_options` + `exam_questions` + `question_topics` |
| Bulk import | ✅ Yes | All question tables in batches |
| Create battle | ✅ Yes | `battles` + `battle_questions` |
| Finalize battle | ✅ Yes | `battles` + `user_ratings` + `user_xp` |
| Join challenge | ✅ Yes | `friend_challenges` + creates battle |
| Record answer | ❌ No | `battle_answers` (single INSERT with ON CONFLICT) |

---

## Auto-Update Trigger
All tables with `updated_at` have this PostgreSQL trigger:
```sql
CREATE OR REPLACE FUNCTION trigger_set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
```
Applied to: `exams`, `users`, `questions`, `user_ratings`, `user_xp`, `admin_users`, `question_translations`.

