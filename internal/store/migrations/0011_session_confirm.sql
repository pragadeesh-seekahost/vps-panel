-- Sensitive actions need the password re-entered within the last few
-- minutes (signing in counts): until when this session may take them.
ALTER TABLE sessions ADD COLUMN confirmed_until INTEGER NOT NULL DEFAULT 0;
