# ExamArena — Database Design, ERD & Migration Plan

## 1. Entity-Relationship Diagram

The complete schema comprises 25 normalized tables designed for high concurrency, zero data corruption, and multi-tenant exam partitioning.

```mermaid
erDiagram
    EXAMS ||--o{ USERS : "active_exam_id"
    EXAMS ||--o{ EXAM_SECTIONS : "contains"
    EXAMS ||--o{ EXAM_SUBJECTS : "links"
    EXAMS ||--o{ EXAM_QUESTIONS : "maps"
    EXAMS ||--o{ BATTLES : "hosts"
    EXAMS ||--o{ USER_RATINGS : "scored_in"
    EXAMS ||--o{ RATING_HISTORY : "tracks"
    EXAMS ||--o{ FRIEND_CHALLENGES : "scoped_to"
    EXAMS ||--o{ PRACTICE_SESSIONS : "practiced_in"

    SUBJECTS ||--o{ TOPICS : "categorizes"
    SUBJECTS ||--o{ EXAM_SUBJECTS : "included_in"
    SUBJECTS ||--o{ PRACTICE_SESSIONS : "selected_in"

    TOPICS ||--o{ QUESTION_TOPICS : "tags"
    TOPICS ||--o{ PRACTICE_SESSIONS : "filtered_by"

    QUESTIONS ||--o{ QUESTION_OPTIONS : "has_choices"
    QUESTIONS ||--o{ QUESTION_TOPICS : "belongs_to"
    QUESTIONS ||--o{ EXAM_QUESTIONS : "curated_in"
    QUESTIONS ||--o{ BATTLE_QUESTIONS : "served_in"
    QUESTIONS ||--o{ BATTLE_ANSWERS : "evaluated_in"
    QUESTIONS ||--o{ PRACTICE_ANSWERS : "answered_in"
    QUESTIONS ||--o{ QUESTION_TRANSLATIONS : "translated_to"

    QUESTION_OPTIONS ||--o{ QUESTION_OPTION_TRANSLATIONS : "translated_to"
    QUESTION_OPTIONS ||--o{ BATTLE_ANSWERS : "selected_option"

    EXAM_SECTIONS ||--o{ EXAM_QUESTIONS : "groups"

    USERS ||--|| USER_XP : "aggregates"
    USERS ||--o{ XP_TRANSACTIONS : "earns"
    USERS ||--o{ USER_RATINGS : "holds"
    USERS ||--o{ RATING_HISTORY : "progresses"
    USERS ||--o{ REFRESH_TOKENS : "authenticates"
    USERS ||--o{ BATTLES : "plays_p1_or_p2"
    USERS ||--o{ BATTLE_ANSWERS : "submits"
    USERS ||--o{ FRIEND_CHALLENGES : "initiates_or_receives"
    USERS ||--o{ PRACTICE_SESSIONS : "runs"

    BATTLES ||--o{ BATTLE_QUESTIONS : "consists_of"
    BATTLES ||--o{ BATTLE_ANSWERS : "records"
    BATTLES ||--o{ RATING_HISTORY : "originates_from"
    BATTLES ||--o| FRIEND_CHALLENGES : "origin_battle"

    ADMIN_USERS ||--o{ AUDIT_LOGS : "acts_and_logs"
```

---

## 2. PostgreSQL Schema Highlights & Data Integrity

The full DDL is implemented at [`database/migrations/001_initial_schema.sql`](file:///c:/Users/chann/Projects/Exam-Arena/database/migrations/001_initial_schema.sql).

### Table Distribution (25 Entities)

| Category | Tables | Description |
|---|---|---|
| **Exams & Subjects** | `exams`, `subjects`, `topics`, `exam_sections`, `exam_subjects` | Fully configurable catalog. Adding an exam requires zero DDL changes. |
| **Users & Security** | `users`, `refresh_tokens`, `admin_users`, `audit_logs` | Secure auth, role separation, audit trail of all administrative mutations. |
| **Question Bank** | `questions`, `question_options`, `question_topics`, `exam_questions`, `question_translations`, `question_option_translations` | Extensible many-to-many model. Exam-specific scoring, localized content. |
| **Battles & Duels** | `battles`, `battle_questions`, `battle_answers`, `friend_challenges` | Authoritative duel logs, immutable answers, anti-cheat audit trails. |
| **Gamification** | `user_ratings`, `rating_history`, `user_xp`, `xp_transactions` | Per-exam Elo ratings, isolated XP ledger avoiding write lock contention. |
| **Solo Practice** | `practice_sessions`, `practice_answers` | Untimed/timed solo study without polluting real-time duel records. |

### Critical Constraints Enforced in Schema

1. **Question-Exam Decoupling**:
   ```sql
   CREATE TABLE exam_questions (
       id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
       exam_id         UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
       question_id     UUID NOT NULL REFERENCES questions(id) ON DELETE RESTRICT,
       section_id      UUID REFERENCES exam_sections(id) ON DELETE SET NULL,
       marks           DECIMAL(5,2) NOT NULL DEFAULT 4.00,
       negative_marks  DECIMAL(5,2) NOT NULL DEFAULT 1.00,
       source_year     VARCHAR(10),
       created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
       CONSTRAINT uq_exam_questions UNIQUE (exam_id, question_id)
   );
   ```
   *Why `ON DELETE RESTRICT` on question_id?* Prevents deleting questions currently linked to published exam curricula.

2. **Historical Battle Preservation**:
   - `battles.exam_id REFERENCES exams(id) ON DELETE RESTRICT`: Changing a user's active exam never cascades or updates past battles.
   - `battles.player_one_id` & `player_two_id` use `ON DELETE RESTRICT`: Player account deletion cannot obliterate duel history; user data anonymization is handled via soft-delete flags.

3. **High-Performance Partial Indexes**:
   - **Queue Lookups**: `CREATE INDEX idx_battles_matchmaking ON battles (exam_id, status, game_mode) WHERE status = 'WAITING';`
   - **Hot Scoring**: `CREATE INDEX idx_question_options_correct ON question_options (question_id) WHERE is_correct = TRUE;`
   - **Token Purge**: `CREATE INDEX idx_refresh_tokens_expiry ON refresh_tokens (expires_at) WHERE revoked_at IS NULL;`

4. **Write-Contention Elimination**:
   - `user_xp` is physically separated from `users`. This avoids row-level exclusive locks on `users` during high-frequency battle completion writes.

---

## 3. Database Migration & Rollback Strategy

### Migration Tooling
We adopt **`golang-migrate/migrate`** with native Go CLI (`cmd/migrate/main.go`) and standard SQL files.

### Migration File Layout
```
database/migrations/
├── 001_initial_schema.up.sql
├── 001_initial_schema.down.sql
├── 002_add_battle_reconnect_tokens.up.sql
└── 002_add_battle_reconnect_tokens.down.sql
```

### Production Zero-Downtime Migration Policy
1. **Expand and Contract Pattern**:
   - Step 1 (Expand): Add nullable columns, new tables, or new indexes concurrently (`CREATE INDEX CONCURRENTLY`).
   - Step 2 (Deploy): Roll out backend instances utilizing both old and new structures.
   - Step 3 (Backfill): Run background data backfill jobs if necessary.
   - Step 4 (Contract): Drop unused columns or apply `NOT NULL` constraints safely.
2. **Transactional DDL**:
   - PostgreSQL executes DDL inside transactions (`BEGIN ... COMMIT`).
   - Migrations that require full table rewrites or locks (e.g. non-concurrent indexes) are scheduled during maintenance or executed using non-locking syntax.
3. **Automated CI/CD Verification**:
   - Every GitHub PR runs migration checks against a clean Docker PostgreSQL instance (both `up` and `down`).

