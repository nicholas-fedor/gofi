-- How each queue entry's file is encoded, so the player can show it without the source. Each
-- column is '' or 0 when unknown.
ALTER TABLE queue ADD COLUMN codec       TEXT    NOT NULL DEFAULT '';
ALTER TABLE queue ADD COLUMN bit_depth   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE queue ADD COLUMN sample_rate INTEGER NOT NULL DEFAULT 0;
