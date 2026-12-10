-- A plan's site list could still name a deleted site, whose number a new site may get.
UPDATE backup_plans SET site_ids = (
    SELECT json_group_array(id) FROM (
        SELECT DISTINCT s.id FROM json_each(backup_plans.site_ids) j JOIN sites s ON s.id = j.value ORDER BY s.id));

CREATE TRIGGER deleted_site_leaves_plans AFTER DELETE ON sites BEGIN
    UPDATE backup_plans SET site_ids = (
        SELECT json_group_array(value) FROM (
            SELECT value FROM json_each(backup_plans.site_ids) WHERE value != OLD.id ORDER BY value))
    WHERE EXISTS (SELECT 1 FROM json_each(backup_plans.site_ids) WHERE value = OLD.id);
END;
