# 06 — Entity-Relationship Diagram

## Complete ER Diagram

```mermaid
erDiagram
    exams {
        UUID id PK
        VARCHAR name
        VARCHAR category
        TEXT description
        exam_status status
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    users {
        UUID id PK
        VARCHAR name
        VARCHAR email
        VARCHAR password_hash
        UUID active_exam_id FK
        TEXT avatar_url
        VARCHAR preferred_language
        INTEGER xp
        INTEGER level
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    subjects {
        UUID id PK
        VARCHAR name
        TEXT description
        TIMESTAMPTZ created_at
    }

    topics {
        UUID id PK
        UUID subject_id FK
        VARCHAR name
        TIMESTAMPTZ created_at
    }

    exam_sections {
        UUID id PK
        UUID exam_id FK
        VARCHAR name
        TEXT description
        INTEGER sort_order
    }

    exam_subjects {
        UUID exam_id FK
        UUID subject_id FK
    }

    questions {
        UUID id PK
        TEXT question_text
        question_type question_type
        difficulty_level difficulty
        TEXT explanation
        VARCHAR language
        question_status status
        INTEGER version
        UUID created_by FK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    question_options {
        UUID id PK
        UUID question_id FK
        TEXT option_text
        VARCHAR option_label
        BOOLEAN is_correct
        INTEGER sort_order
    }

    question_topics {
        UUID question_id FK
        UUID topic_id FK
    }

    exam_questions {
        UUID id PK
        UUID exam_id FK
        UUID question_id FK
        UUID section_id FK
        DECIMAL marks
        DECIMAL negative_marks
        VARCHAR source_year
        TIMESTAMPTZ created_at
    }

    battles {
        UUID id PK
        UUID exam_id FK
        game_mode game_mode
        battle_status status
        UUID player_one_id FK
        UUID player_two_id FK
        UUID winner_id FK
        DECIMAL player_one_score
        DECIMAL player_two_score
        JSONB config
        TIMESTAMPTZ started_at
        TIMESTAMPTZ completed_at
        TIMESTAMPTZ created_at
    }

    battle_questions {
        UUID id PK
        UUID battle_id FK
        UUID question_id FK
        INTEGER sequence_number
        INTEGER duration_seconds
        DECIMAL marks
        TIMESTAMPTZ created_at
    }

    battle_answers {
        UUID id PK
        UUID battle_id FK
        UUID question_id FK
        UUID user_id FK
        UUID selected_option_id FK
        TEXT selected_value
        BOOLEAN is_correct
        INTEGER response_time_ms
        DECIMAL score
        DECIMAL bonus_score
        TIMESTAMPTZ submitted_at
    }

    user_ratings {
        UUID id PK
        UUID user_id FK
        UUID exam_id FK
        INTEGER rating
        INTEGER total_battles
        INTEGER wins
        INTEGER losses
        INTEGER draws
        INTEGER win_streak
        INTEGER best_win_streak
        TIMESTAMPTZ updated_at
    }

    user_xp {
        UUID id PK
        UUID user_id FK
        BIGINT total_xp
        INTEGER current_level
        TIMESTAMPTZ updated_at
    }

    xp_transactions {
        UUID id PK
        UUID user_id FK
        INTEGER amount
        xp_source source
        UUID reference_id
        TIMESTAMPTZ created_at
    }

    rating_history {
        UUID id PK
        UUID user_id FK
        UUID exam_id FK
        INTEGER old_rating
        INTEGER new_rating
        UUID battle_id FK
        TIMESTAMPTZ created_at
    }

    refresh_tokens {
        UUID id PK
        UUID user_id FK
        VARCHAR token_hash
        TIMESTAMPTZ expires_at
        TIMESTAMPTZ revoked_at
        TIMESTAMPTZ created_at
    }

    friend_challenges {
        UUID id PK
        UUID challenger_id FK
        UUID challenged_id FK
        UUID exam_id FK
        game_mode game_mode
        VARCHAR invite_code
        challenge_status status
        TIMESTAMPTZ expires_at
        UUID battle_id FK
        TIMESTAMPTZ created_at
    }

    practice_sessions {
        UUID id PK
        UUID user_id FK
        UUID exam_id FK
        UUID subject_id FK
        UUID topic_id FK
        INTEGER total_questions
        INTEGER correct_answers
        TIMESTAMPTZ started_at
        TIMESTAMPTZ completed_at
    }

    practice_answers {
        UUID id PK
        UUID session_id FK
        UUID question_id FK
        UUID selected_option_id FK
        TEXT selected_value
        BOOLEAN is_correct
        INTEGER response_time_ms
        TIMESTAMPTZ created_at
    }

    admin_users {
        UUID id PK
        VARCHAR email
        VARCHAR name
        VARCHAR password_hash
        admin_role role
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    audit_logs {
        UUID id PK
        UUID admin_user_id FK
        VARCHAR action
        VARCHAR entity_type
        UUID entity_id
        JSONB details
        TIMESTAMPTZ created_at
    }

    question_translations {
        UUID id PK
        UUID question_id FK
        VARCHAR language
        TEXT question_text
        TEXT explanation
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }

    question_option_translations {
        UUID id PK
        UUID option_id FK
        VARCHAR language
        TEXT option_text
    }

    %% User relationships
    users ||--o{ refresh_tokens : "has"
    users ||--o| user_xp : "has one"
    users ||--o{ user_ratings : "has rating per exam"
    users ||--o{ xp_transactions : "earns"
    users ||--o{ rating_history : "history"
    users ||--o{ battle_answers : "submits"
    users ||--o{ practice_sessions : "starts"
    users ||--o{ questions : "created_by"
    users }o--o| exams : "active_exam_id"

    %% Exam relationships
    exams ||--o{ exam_sections : "has sections"
    exams ||--o{ exam_subjects : "covers subjects"
    exams ||--o{ exam_questions : "contains questions"
    exams ||--o{ battles : "battleground for"
    exams ||--o{ user_ratings : "rating per exam"
    exams ||--o{ friend_challenges : "challenged on"
    exams ||--o{ practice_sessions : "practiced on"
    exams ||--o{ rating_history : "in"

    %% Subject/Topic relationships
    subjects ||--o{ topics : "has topics"
    subjects ||--o{ exam_subjects : "linked to exams"

    %% Question relationships
    questions ||--o{ question_options : "has options"
    questions ||--o{ question_topics : "tagged with topics"
    questions ||--o{ exam_questions : "assigned to exams"
    questions ||--o{ battle_questions : "used in battles"
    questions ||--o{ battle_answers : "answered in"
    questions ||--o{ practice_answers : "answered in"
    questions ||--o{ question_translations : "translated"

    %% Many-to-many junctions
    topics ||--o{ question_topics : "tags questions"
    exam_sections ||--o{ exam_questions : "groups"

    %% Battle relationships
    battles ||--o{ battle_questions : "has"
    battles ||--o{ battle_answers : "records"
    battles ||--o{ rating_history : "causes"
    battles }|--o| friend_challenges : "spawned from"

    %% Practice relationships
    practice_sessions ||--o{ practice_answers : "contains"

    %% Option relationships
    question_options ||--o{ battle_answers : "selected in"
    question_options ||--o{ practice_answers : "selected in"
    question_options ||--o{ question_option_translations : "translated"

    %% Admin
    admin_users ||--o{ audit_logs : "creates"
```

---

## Relationship Summary

### One-to-One
| Table A | Table B | Description |
|---|---|---|
| `users` | `user_xp` | Each user has exactly one XP record |

### One-to-Many
| Parent | Child | Description |
|---|---|---|
| `users` | `refresh_tokens` | A user can have multiple active tokens |
| `users` | `user_ratings` | A user has one rating per exam |
| `users` | `battle_answers` | A user answers many questions in battles |
| `exams` | `exam_sections` | An exam has ordered sections |
| `subjects` | `topics` | A subject has many topics |
| `questions` | `question_options` | A question has 2-5 answer options |
| `battles` | `battle_questions` | A battle has 5 or 10 questions |
| `battles` | `battle_answers` | A battle records all player answers |
| `practice_sessions` | `practice_answers` | A session records all answers |
| `admin_users` | `audit_logs` | An admin creates many log entries |
| `questions` | `question_translations` | A question has translations per language |

### Many-to-Many (via Junction Tables)
| Entity A | Entity B | Junction Table |
|---|---|---|
| `exams` | `subjects` | `exam_subjects` |
| `questions` | `topics` | `question_topics` |
| `exams` | `questions` | `exam_questions` (with extra data: marks, year) |

---

## Cascade Behavior

| Table | ON DELETE RULE | Effect |
|---|---|---|
| `users.active_exam_id` | SET NULL | Deleting an exam clears users' active exam |
| `questions.created_by` | SET NULL | Deleting a user orphans their questions |
| `topics` (from subjects) | CASCADE | Deleting a subject deletes its topics |
| `exam_sections` (from exams) | CASCADE | Deleting an exam removes its sections |
| `exam_questions` (exam side) | CASCADE | Deleting an exam removes its question links |
| `exam_questions` (question side) | **RESTRICT** | Cannot delete a question that's linked to an exam |
| `battle_questions` (from battles) | CASCADE | Deleting a battle removes its questions |
| `battle_answers` (from battles) | CASCADE | Deleting a battle removes all answers |
| `refresh_tokens` (from users) | CASCADE | Deleting a user revokes all their tokens |
| `user_ratings` (from users) | CASCADE | Deleting a user removes all their ratings |

---

## Key Constraints

| Constraint Name | Table | Columns | Purpose |
|---|---|---|---|
| `uq_users_email` | users | email | No duplicate accounts |
| `uq_exam_questions` | exam_questions | (exam_id, question_id) | No duplicate question in same exam |
| `uq_battle_question` | battle_questions | (battle_id, question_id) | No duplicate question in battle |
| `uq_battle_question_seq` | battle_questions | (battle_id, sequence_number) | Ordered sequence integrity |
| `uq_battle_answer` | battle_answers | (battle_id, question_id, user_id) | No duplicate answers |
| `uq_user_rating` | user_ratings | (user_id, exam_id) | One rating per user per exam |
| `uq_user_xp` | user_xp | (user_id) | One XP record per user |
| `uq_exam_sections_order` | exam_sections | (exam_id, sort_order) | Unique position per exam |
| `uq_invite_code` | friend_challenges | invite_code | No duplicate challenge codes |
| `uq_question_translation` | question_translations | (question_id, language) | One translation per language |

