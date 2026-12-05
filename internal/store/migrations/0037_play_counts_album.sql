-- The album each counted item belongs to, as its source names the album, so a source's albums can
-- be ordered by the plays of their tracks. It starts from the newest play the history kept of the
-- item. An item whose plays keep no album has the empty album.
ALTER TABLE play_counts ADD COLUMN album_ref TEXT NOT NULL DEFAULT '';

UPDATE play_counts SET album_ref = coalesce((
	SELECT p.album_ref FROM plays p WHERE p.source = play_counts.source AND p.ref = play_counts.ref
	ORDER BY p.id DESC LIMIT 1
), '');

-- Sums the plays of a source's albums.
CREATE INDEX play_counts_album ON play_counts (source, album_ref);
