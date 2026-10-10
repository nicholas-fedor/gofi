-- The ref of each queue entry's album in its source, so the player can show the album's cover
-- art without the source listing the album again. It is '' when unknown, as it is for entries
-- queued before this migration, files played by path that the index does not hold, and radio
-- stations.
ALTER TABLE queue ADD COLUMN album_ref TEXT NOT NULL DEFAULT '';
