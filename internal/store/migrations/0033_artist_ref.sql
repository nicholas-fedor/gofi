-- The ref of each kept track's album artist in its source, as the source lists its artists, so a
-- track's artist opens and favorites under the same ref as in the Artists view. It is '' when
-- unknown, as it is for the tracks kept before this migration and for sources that list no
-- artists.
ALTER TABLE queue ADD COLUMN artist_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE playlist_entries ADD COLUMN artist_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE favorites ADD COLUMN artist_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE plays ADD COLUMN artist_ref TEXT NOT NULL DEFAULT '';
