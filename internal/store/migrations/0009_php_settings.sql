-- PHP limits a site owner chose (JSON agentproto.PHPSettings); '' = defaults.
ALTER TABLE sites ADD COLUMN php_settings TEXT NOT NULL DEFAULT '';
