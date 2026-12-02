-- A staging copy is a site of its own that remembers the live site it was
-- copied from (and is pushed back to). A live site with a staging copy
-- cannot be deleted before its copy.
ALTER TABLE sites ADD COLUMN staging_of INTEGER REFERENCES sites (id);
