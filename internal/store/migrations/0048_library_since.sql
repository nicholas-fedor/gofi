-- library_since is when an edit or a new sign-in gave a source another library or another user, in Unix
-- seconds, or 0 for a source that never changed either.
--
-- What gofi kept from the source before then, such as a play that waits for its server, belongs to the library
-- before.
ALTER TABLE sources ADD COLUMN library_since INTEGER NOT NULL DEFAULT 0;
