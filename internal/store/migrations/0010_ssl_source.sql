-- Where a site's certificate came from: '' (none yet), 'letsencrypt' or
-- 'custom' (uploaded by the owner; never renewed automatically).
ALTER TABLE sites ADD COLUMN ssl_source TEXT NOT NULL DEFAULT '';
UPDATE sites SET ssl_source = 'letsencrypt' WHERE ssl_expires > 0;
