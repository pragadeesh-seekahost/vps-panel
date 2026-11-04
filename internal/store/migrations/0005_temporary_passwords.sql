-- Accounts created by the owner get a temporary password that must be
-- replaced at first sign-in.
ALTER TABLE users ADD COLUMN must_change_password INTEGER NOT NULL DEFAULT 0;
