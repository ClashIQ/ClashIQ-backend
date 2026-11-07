-- ============================================================================
-- ExamArena — Migration: 002_auth_enhancements.sql
-- Description: Adds support for Email OTP Verification, Mobile Phone OTP
--              Signup/Login, and Google OAuth Identity Federation.
-- ============================================================================

-- 1. Relax constraints on users table for alternative auth providers
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;
ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;

-- 2. Add phone, verification flags, and Google OAuth fields
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone VARCHAR(20) UNIQUE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_email_verified BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_phone_verified BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS google_id VARCHAR(255) UNIQUE;

-- 3. Indexes for fast identity lookup
CREATE INDEX IF NOT EXISTS idx_users_phone ON users (phone) WHERE phone IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_google_id ON users (google_id) WHERE google_id IS NOT NULL;

-- 4. OTP Verifications table (tracks OTPs across email, mobile, and reset flows)
CREATE TABLE IF NOT EXISTS otp_verifications (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    identifier  VARCHAR(320) NOT NULL,            -- Normalized email or E.164 phone number
    otp_hash    VARCHAR(255) NOT NULL,            -- SHA-256 hash of OTP code
    purpose     VARCHAR(50) NOT NULL,             -- 'EMAIL_VERIFICATION', 'PHONE_AUTH', 'PASSWORD_RESET'
    attempts    INTEGER NOT NULL DEFAULT 0,       -- Failed attempt counter
    expires_at  TIMESTAMPTZ NOT NULL,             -- Validity window
    consumed_at TIMESTAMPTZ,                      -- Null = unused, set when verified
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_otp_identifier_purpose ON otp_verifications (identifier, purpose);
CREATE INDEX IF NOT EXISTS idx_otp_active ON otp_verifications (identifier, purpose, expires_at) WHERE consumed_at IS NULL;

