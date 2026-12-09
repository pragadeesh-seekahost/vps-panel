-- The sites a plan backs up when all_sites = 0; a deleted site leaves every plan.
CREATE TABLE backup_plan_sites (
    plan_id INTEGER NOT NULL REFERENCES backup_plans (id) ON DELETE CASCADE,
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    PRIMARY KEY (plan_id, site_id)
);

INSERT INTO backup_plan_sites (plan_id, site_id)
    SELECT DISTINCT p.id, s.id FROM backup_plans p, json_each(p.site_ids) j JOIN sites s ON s.id = j.value;

ALTER TABLE backup_plans DROP COLUMN site_ids;
