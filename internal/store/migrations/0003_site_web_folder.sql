-- The folder inside a site's files that Nginx serves ('' = the files folder itself).
ALTER TABLE sites ADD COLUMN web_folder TEXT NOT NULL DEFAULT '';
