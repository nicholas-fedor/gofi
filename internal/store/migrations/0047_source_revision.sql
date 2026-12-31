-- revision counts how often a source was edited to another address, user, or detail, or signed in to again. The
-- source may give another library from then on.
--
-- A copy of a server's listings keeps the revision it was made at. A source lists from the copies of its own
-- revision alone. The sources and the copies made before start at the same revision, so each copy stays in use.
ALTER TABLE sources ADD COLUMN revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE mirror_state ADD COLUMN revision INTEGER NOT NULL DEFAULT 0;
