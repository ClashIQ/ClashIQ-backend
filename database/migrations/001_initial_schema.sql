-- ============================================================================
-- ExamArena — Complete PostgreSQL Schema
-- Migration: 001_initial_schema
-- Description: Full DDL for the ExamArena competitive exam gaming platform.
-- ============================================================================

-- Enable UUID generation (built-in since PG 13)
-- CREATE EXTENSION IF NOT EXISTS "pgcrypto"; -- Only needed for PG < 13

-- ============================================================================
-- ENUM TYPES
-- Using PostgreSQL native ENUMs for type safety and query readability.
-- ENUMs are preferred over CHECK constraints here because these value sets
-- are stable, domain-intrinsic, and shared across multiple columns/tables.
-- ============================================================================

CREATE TYPE exam_status AS ENUM ('ACTIVE', 'INACTIVE');

CREATE TYPE question_type AS ENUM ('MCQ_SINGLE', 'MCQ_MULTIPLE', 'NUMERICAL', 'TRUE_FALSE');

CREATE TYPE difficulty_level AS ENUM ('EASY', 'MEDIUM', 'HARD');

CREATE TYPE question_status AS ENUM ('DRAFT', 'PUBLISHED', 'ARCHIVED');

CREATE TYPE game_mode AS ENUM ('QUICK_DUEL', 'CLASSIC_DUEL', 'FRIEND_CHALLENGE');

CREATE TYPE battle_status AS ENUM (
    'WAITING',        -- Player 1 queued, waiting for opponent
    'MATCHED',        -- Both players matched by matchmaker
    'READY',          -- Both players confirmed ready
    'STARTING',       -- Countdown phase before questions
    'IN_PROGRESS',    -- Battle actively underway
    'COMPLETED',      -- Both players finished answering
    'RESULT_PUBLISHED', -- Results computed and broadcast
    'CANCELLED',      -- Cancelled before start
    'EXPIRED',        -- Timed out waiting for match
    'ABORTED'         -- Terminated mid-game (disconnect, cheat detection)
);

CREATE TYPE xp_source AS ENUM (
    'BATTLE_WIN',
    'BATTLE_LOSS',
    'BATTLE_DRAW',
    'PRACTICE',
    'STREAK_BONUS',
    'DAILY_BONUS'
);

CREATE TYPE admin_role AS ENUM ('SUPER_ADMIN', 'ADMIN', 'MODERATOR');

CREATE TYPE challenge_status AS ENUM ('PENDING', 'ACCEPTED', 'EXPIRED', 'CANCELLED');


-- ============================================================================
-- 1. EXAMS
-- Top-level competitive exam entity (e.g., JEE Main, NEET, GATE CSE).
-- ============================================================================
CREATE TABLE exams (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(255) NOT NULL,
    category    VARCHAR(100),                         -- e.g. "Engineering", "Medical"
    description TEXT,
    status      exam_status NOT NULL DEFAULT 'ACTIVE',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_exams_status ON exams (status);
CREATE INDEX idx_exams_category ON exams (category);


-- ============================================================================
-- 2. USERS
-- Application end-users. active_exam_id tracks their currently selected exam
-- context, which drives matchmaking and the question pool.
-- ============================================================================
CREATE TABLE users (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                VARCHAR(150) NOT NULL,
    email               VARCHAR(320) NOT NULL,        -- RFC 5321 max length
    password_hash       VARCHAR(255) NOT NULL,
    active_exam_id      UUID REFERENCES exams(id) ON DELETE SET NULL,
    avatar_url          TEXT,
    preferred_language  VARCHAR(10) DEFAULT 'en',     -- BCP-47 language tag
    xp                  INTEGER NOT NULL DEFAULT 0,
    level               INTEGER NOT NULL DEFAULT 1,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_users_email UNIQUE (email)
);

-- FK index for active_exam_id lookups
CREATE INDEX idx_users_active_exam ON users (active_exam_id);
-- Leaderboard queries: top XP / level
CREATE INDEX idx_users_xp ON users (xp DESC);


-- ============================================================================
-- 3. SUBJECTS
-- Academic subjects (e.g., Physics, Chemistry, Mathematics).
-- ============================================================================
CREATE TABLE subjects (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(255) NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);


-- ============================================================================
-- 4. TOPICS
-- Fine-grained topics within a subject (e.g., Kinematics under Physics).
-- ============================================================================
CREATE TABLE topics (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_id  UUID NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
    name        VARCHAR(255) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_topics_subject ON topics (subject_id);


-- ============================================================================
-- 5. EXAM SECTIONS
-- Ordered sections within an exam (e.g., "Section A - MCQ", "Section B - Numerical").
-- ============================================================================
CREATE TABLE exam_sections (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    exam_id     UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    name        VARCHAR(255) NOT NULL,
    description TEXT,
    sort_order  INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_exam_sections_exam ON exam_sections (exam_id);
-- Ensure deterministic ordering within an exam
CREATE UNIQUE INDEX uq_exam_sections_order ON exam_sections (exam_id, sort_order);


-- ============================================================================
-- 6. EXAM SUBJECTS (Many-to-Many)
-- Maps which subjects are relevant to which exams.
-- ============================================================================
CREATE TABLE exam_subjects (
    exam_id     UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    subject_id  UUID NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,

    PRIMARY KEY (exam_id, subject_id)
);

-- Reverse lookup: which exams include a given subject
CREATE INDEX idx_exam_subjects_subject ON exam_subjects (subject_id);


-- ============================================================================
-- 7. QUESTIONS
-- Central question bank. `version` enables optimistic concurrency for edits.
-- `language` is the primary language of the question; translations are separate.
-- ============================================================================
CREATE TABLE questions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    question_text   TEXT NOT NULL,
    question_type   question_type NOT NULL,
    difficulty      difficulty_level NOT NULL DEFAULT 'MEDIUM',
    explanation     TEXT,                               -- Solution explanation shown post-answer
    language        VARCHAR(10) NOT NULL DEFAULT 'en',
    status          question_status NOT NULL DEFAULT 'DRAFT',
    version         INTEGER NOT NULL DEFAULT 1,        -- Optimistic concurrency control
    created_by      UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_questions_status ON questions (status);
CREATE INDEX idx_questions_type ON questions (question_type);
CREATE INDEX idx_questions_difficulty ON questions (difficulty);
CREATE INDEX idx_questions_created_by ON questions (created_by);
-- Common filter: published questions of a given type and difficulty
CREATE INDEX idx_questions_status_type_diff ON questions (status, question_type, difficulty);


-- ============================================================================
-- 8. QUESTION OPTIONS
-- Answer options for MCQ and TRUE_FALSE questions.
-- ============================================================================
CREATE TABLE question_options (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    question_id UUID NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    option_text TEXT NOT NULL,
    option_label VARCHAR(5) NOT NULL,                  -- A, B, C, D, etc.
    is_correct  BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order  INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_question_options_question ON question_options (question_id);
-- Fast correct-answer lookup for scoring
CREATE INDEX idx_question_options_correct ON question_options (question_id) WHERE is_correct = TRUE;


-- ============================================================================
-- 9. QUESTION TOPICS (Many-to-Many)
-- Tags questions with one or more topics for topic-based filtering/practice.
-- ============================================================================
CREATE TABLE question_topics (
    question_id UUID NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    topic_id    UUID NOT NULL REFERENCES topics(id) ON DELETE CASCADE,

    PRIMARY KEY (question_id, topic_id)
);

-- Reverse lookup: all questions for a given topic
CREATE INDEX idx_question_topics_topic ON question_topics (topic_id);


-- ============================================================================
-- 10. EXAM QUESTIONS (Junction Table)
-- Maps questions into specific exams with per-exam scoring rules.
-- `section_id` optionally ties a question to an exam_section.
-- `source_year` tracks the original exam year (e.g., "2023" for JEE 2023).
-- ============================================================================
CREATE TABLE exam_questions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    exam_id         UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    question_id     UUID NOT NULL REFERENCES questions(id) ON DELETE RESTRICT, -- Prevent accidental question deletion
    section_id      UUID REFERENCES exam_sections(id) ON DELETE SET NULL,
    marks           DECIMAL(5,2) NOT NULL DEFAULT 4.00,
    negative_marks  DECIMAL(5,2) NOT NULL DEFAULT 1.00,
    source_year     VARCHAR(10),                       -- e.g., "2024", "2023-S1"
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_exam_questions UNIQUE (exam_id, question_id)
);

CREATE INDEX idx_exam_questions_question ON exam_questions (question_id);
CREATE INDEX idx_exam_questions_section ON exam_questions (section_id);
-- Filter by exam + year (e.g., show all JEE 2024 questions)
CREATE INDEX idx_exam_questions_exam_year ON exam_questions (exam_id, source_year);


-- ============================================================================
-- 11. BATTLES
-- Core real-time duel entity. Config JSONB stores flexible scoring/timing
-- rules (e.g., {"time_per_question": 30, "total_questions": 10}).
-- Both score columns are nullable until the battle completes.
-- ============================================================================
CREATE TABLE battles (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    exam_id         UUID NOT NULL REFERENCES exams(id) ON DELETE RESTRICT,
    game_mode       game_mode NOT NULL,
    status          battle_status NOT NULL DEFAULT 'WAITING',
    player_one_id   UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    player_two_id   UUID REFERENCES users(id) ON DELETE RESTRICT,   -- NULL while WAITING
    winner_id       UUID REFERENCES users(id) ON DELETE SET NULL,
    player_one_score DECIMAL(7,2) DEFAULT 0,
    player_two_score DECIMAL(7,2) DEFAULT 0,
    config          JSONB NOT NULL DEFAULT '{}',
    started_at      TIMESTAMPTZ,                        -- Set when status → IN_PROGRESS
    completed_at    TIMESTAMPTZ,                        -- Set when status → COMPLETED
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Matchmaking: find WAITING battles for a specific exam
CREATE INDEX idx_battles_matchmaking ON battles (exam_id, status, game_mode) WHERE status = 'WAITING';
-- Player history queries
CREATE INDEX idx_battles_player_one ON battles (player_one_id, created_at DESC);
CREATE INDEX idx_battles_player_two ON battles (player_two_id, created_at DESC);
-- Status-based dashboards and cleanup jobs
CREATE INDEX idx_battles_status ON battles (status);
-- Recent battles for an exam
CREATE INDEX idx_battles_exam_created ON battles (exam_id, created_at DESC);


-- ============================================================================
-- 12. BATTLE QUESTIONS
-- The ordered set of questions selected for a specific battle instance.
-- ============================================================================
CREATE TABLE battle_questions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    battle_id       UUID NOT NULL REFERENCES battles(id) ON DELETE CASCADE,
    question_id     UUID NOT NULL REFERENCES questions(id) ON DELETE RESTRICT,
    sequence_number INTEGER NOT NULL,                   -- 1-based display order
    duration_seconds INTEGER NOT NULL DEFAULT 30,       -- Per-question time limit
    marks           DECIMAL(5,2) NOT NULL DEFAULT 4.00,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_battle_question UNIQUE (battle_id, question_id),
    CONSTRAINT uq_battle_question_seq UNIQUE (battle_id, sequence_number)
);

CREATE INDEX idx_battle_questions_battle ON battle_questions (battle_id);


-- ============================================================================
-- 13. BATTLE ANSWERS
-- Each player's response to each question in a battle. Supports both MCQ
-- (selected_option_id) and NUMERICAL (selected_value) question types.
-- bonus_score tracks speed bonuses or streak multipliers.
-- ============================================================================
CREATE TABLE battle_answers (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    battle_id         UUID NOT NULL REFERENCES battles(id) ON DELETE CASCADE,
    question_id       UUID NOT NULL REFERENCES questions(id) ON DELETE RESTRICT,
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    selected_option_id UUID REFERENCES question_options(id) ON DELETE SET NULL,
    selected_value    TEXT,                              -- For NUMERICAL answers
    is_correct        BOOLEAN NOT NULL DEFAULT FALSE,
    response_time_ms  INTEGER NOT NULL DEFAULT 0,       -- Milliseconds to answer
    score             DECIMAL(5,2) NOT NULL DEFAULT 0,  -- Marks awarded (can be negative)
    bonus_score       DECIMAL(5,2) NOT NULL DEFAULT 0,
    submitted_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_battle_answer UNIQUE (battle_id, question_id, user_id)
);

-- Fast lookup: all answers for a battle (scoreboard computation)
CREATE INDEX idx_battle_answers_battle ON battle_answers (battle_id);
-- Player answer history
CREATE INDEX idx_battle_answers_user ON battle_answers (user_id, submitted_at DESC);
-- Composite: battle + user for result aggregation
CREATE INDEX idx_battle_answers_battle_user ON battle_answers (battle_id, user_id);


-- ============================================================================
-- 14. USER RATINGS
-- Elo-style rating per user per exam. Initialized at 1200.
-- win_streak / best_win_streak track consecutive-win mechanics for bonuses.
-- ============================================================================
CREATE TABLE user_ratings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    exam_id         UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    rating          INTEGER NOT NULL DEFAULT 1200,
    total_battles   INTEGER NOT NULL DEFAULT 0,
    wins            INTEGER NOT NULL DEFAULT 0,
    losses          INTEGER NOT NULL DEFAULT 0,
    draws           INTEGER NOT NULL DEFAULT 0,
    win_streak      INTEGER NOT NULL DEFAULT 0,
    best_win_streak INTEGER NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_user_rating UNIQUE (user_id, exam_id)
);

-- Leaderboard: top-rated players for a given exam
CREATE INDEX idx_user_ratings_exam_rating ON user_ratings (exam_id, rating DESC);
-- User profile: all ratings for a user
CREATE INDEX idx_user_ratings_user ON user_ratings (user_id);


-- ============================================================================
-- 15. USER XP
-- Aggregate XP tracker. Separated from users table to reduce write contention
-- on the hot users row during concurrent battles.
-- ============================================================================
CREATE TABLE user_xp (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    total_xp        BIGINT NOT NULL DEFAULT 0,
    current_level   INTEGER NOT NULL DEFAULT 1,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_user_xp UNIQUE (user_id)
);


-- ============================================================================
-- 16. XP TRANSACTIONS
-- Append-only ledger for all XP changes. reference_id links to the causal
-- entity (e.g., battle_id for BATTLE_WIN).
-- ============================================================================
CREATE TABLE xp_transactions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    amount          INTEGER NOT NULL,                   -- Can be negative for penalties
    source          xp_source NOT NULL,
    reference_id    UUID,                               -- Polymorphic FK (battle, session, etc.)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_xp_transactions_user ON xp_transactions (user_id, created_at DESC);
CREATE INDEX idx_xp_transactions_source ON xp_transactions (source);
CREATE INDEX idx_xp_transactions_ref ON xp_transactions (reference_id) WHERE reference_id IS NOT NULL;


-- ============================================================================
-- 17. RATING HISTORY
-- Immutable log of every rating change for charting and auditing.
-- ============================================================================
CREATE TABLE rating_history (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    exam_id     UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    old_rating  INTEGER NOT NULL,
    new_rating  INTEGER NOT NULL,
    battle_id   UUID NOT NULL REFERENCES battles(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Rating progression chart for a user in an exam
CREATE INDEX idx_rating_history_user_exam ON rating_history (user_id, exam_id, created_at DESC);
CREATE INDEX idx_rating_history_battle ON rating_history (battle_id);


-- ============================================================================
-- 18. REFRESH TOKENS
-- JWT refresh token store. token_hash stores bcrypt/argon2 hash, never plaintext.
-- revoked_at is set on explicit logout or rotation; cleanup jobs purge expired rows.
-- ============================================================================
CREATE TABLE refresh_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  VARCHAR(512) NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,                            -- NULL = active token
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_refresh_tokens_user ON refresh_tokens (user_id);
-- Lookup by hash for token validation
CREATE INDEX idx_refresh_tokens_hash ON refresh_tokens (token_hash);
-- Cleanup job: find expired or revoked tokens
CREATE INDEX idx_refresh_tokens_expiry ON refresh_tokens (expires_at) WHERE revoked_at IS NULL;


-- ============================================================================
-- 19. FRIEND CHALLENGES
-- Invite-code-based challenge system. The challenged_id is NULL for open
-- invite links. Once accepted, battle_id links to the spawned battle.
-- ============================================================================
CREATE TABLE friend_challenges (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    challenger_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    challenged_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    exam_id         UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    game_mode       game_mode NOT NULL,
    invite_code     VARCHAR(20) NOT NULL,
    status          challenge_status NOT NULL DEFAULT 'PENDING',
    expires_at      TIMESTAMPTZ NOT NULL,
    battle_id       UUID REFERENCES battles(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_invite_code UNIQUE (invite_code)
);

CREATE INDEX idx_friend_challenges_challenger ON friend_challenges (challenger_id, status);
CREATE INDEX idx_friend_challenges_challenged ON friend_challenges (challenged_id, status);
-- Expiry cleanup
CREATE INDEX idx_friend_challenges_expires ON friend_challenges (expires_at) WHERE status = 'PENDING';


-- ============================================================================
-- 20. PRACTICE SESSIONS
-- Solo practice mode. Optionally scoped to a specific subject and/or topic.
-- ============================================================================
CREATE TABLE practice_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    exam_id         UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    subject_id      UUID REFERENCES subjects(id) ON DELETE SET NULL,
    topic_id        UUID REFERENCES topics(id) ON DELETE SET NULL,
    total_questions  INTEGER NOT NULL DEFAULT 0,
    correct_answers  INTEGER NOT NULL DEFAULT 0,
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at    TIMESTAMPTZ                         -- NULL = in progress
);

CREATE INDEX idx_practice_sessions_user ON practice_sessions (user_id, started_at DESC);
CREATE INDEX idx_practice_sessions_user_exam ON practice_sessions (user_id, exam_id);


-- ============================================================================
-- 21. PRACTICE ANSWERS
-- Individual answers within a practice session.
-- ============================================================================
CREATE TABLE practice_answers (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id        UUID NOT NULL REFERENCES practice_sessions(id) ON DELETE CASCADE,
    question_id       UUID NOT NULL REFERENCES questions(id) ON DELETE RESTRICT,
    selected_option_id UUID REFERENCES question_options(id) ON DELETE SET NULL,
    selected_value    TEXT,
    is_correct        BOOLEAN NOT NULL DEFAULT FALSE,
    response_time_ms  INTEGER NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_practice_answers_session ON practice_answers (session_id);
CREATE INDEX idx_practice_answers_question ON practice_answers (question_id);


-- ============================================================================
-- 22. ADMIN USERS
-- Separate from application users for security isolation. Admin credentials
-- and sessions are completely decoupled from the player user base.
-- ============================================================================
CREATE TABLE admin_users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           VARCHAR(320) NOT NULL,
    name            VARCHAR(150) NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,
    role            admin_role NOT NULL DEFAULT 'MODERATOR',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_admin_email UNIQUE (email)
);


-- ============================================================================
-- 23. AUDIT LOGS
-- Append-only log of admin actions for compliance and debugging.
-- entity_type + entity_id form a polymorphic reference to the affected row.
-- ============================================================================
CREATE TABLE audit_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id   UUID NOT NULL REFERENCES admin_users(id) ON DELETE RESTRICT,
    action          VARCHAR(100) NOT NULL,               -- e.g., "CREATE_QUESTION", "BAN_USER"
    entity_type     VARCHAR(100) NOT NULL,               -- e.g., "question", "user", "exam"
    entity_id       UUID,                                -- The affected row's PK
    details         JSONB DEFAULT '{}',                  -- Arbitrary before/after payload
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_logs_admin ON audit_logs (admin_user_id, created_at DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id);
CREATE INDEX idx_audit_logs_action ON audit_logs (action);
-- Time-range scans for compliance queries
CREATE INDEX idx_audit_logs_created ON audit_logs (created_at DESC);


-- ============================================================================
-- 24. QUESTION TRANSLATIONS
-- i18n support for question text and explanations.
-- The base language content lives in the questions table; translations live here.
-- ============================================================================
CREATE TABLE question_translations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    question_id     UUID NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    language        VARCHAR(10) NOT NULL,                -- BCP-47 tag
    question_text   TEXT NOT NULL,
    explanation     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_question_translation UNIQUE (question_id, language)
);


-- ============================================================================
-- 25. QUESTION OPTION TRANSLATIONS
-- i18n support for answer options.
-- ============================================================================
CREATE TABLE question_option_translations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    option_id   UUID NOT NULL REFERENCES question_options(id) ON DELETE CASCADE,
    language    VARCHAR(10) NOT NULL,
    option_text TEXT NOT NULL,

    CONSTRAINT uq_option_translation UNIQUE (option_id, language)
);

CREATE INDEX idx_option_translations_option ON question_option_translations (option_id);


-- ============================================================================
-- UPDATED_AT TRIGGER
-- Automatically maintains updated_at columns on UPDATE.
-- ============================================================================
CREATE OR REPLACE FUNCTION trigger_set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Apply to all tables with updated_at
CREATE TRIGGER set_updated_at BEFORE UPDATE ON exams
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON questions
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON user_ratings
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON user_xp
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON admin_users
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON question_translations
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();
