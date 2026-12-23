-- What a destination's backups take up there, measured after each backup run and check.
ALTER TABLE backup_destinations ADD COLUMN stored_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE backup_destinations ADD COLUMN stored_at INTEGER NOT NULL DEFAULT 0;
