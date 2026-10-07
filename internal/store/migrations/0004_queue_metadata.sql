-- Display metadata for queue entries, so the player can show them without the source.
ALTER TABLE queue ADD COLUMN artist      TEXT    NOT NULL DEFAULT '';
ALTER TABLE queue ADD COLUMN album       TEXT    NOT NULL DEFAULT '';
ALTER TABLE queue ADD COLUMN year        INTEGER NOT NULL DEFAULT 0;
ALTER TABLE queue ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
