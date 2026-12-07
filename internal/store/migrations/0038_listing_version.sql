-- The listings of the local files keep the order of their rows in memory, so a page costs the
-- same at any depth and in any order. They read the orders again once the version below has
-- changed. The triggers raise it with every change to what a listing shows or sorts by, so a scan
-- that changed nothing a listing shows leaves the kept orders in place.
CREATE TABLE listing_version (
	id      INTEGER PRIMARY KEY CHECK (id = 1),
	version INTEGER NOT NULL
) STRICT;

INSERT INTO listing_version VALUES (1, 0);

CREATE TRIGGER tracks_listing_ai AFTER INSERT ON tracks BEGIN
	UPDATE listing_version SET version = version + 1;
END;

CREATE TRIGGER tracks_listing_ad AFTER DELETE ON tracks BEGIN
	UPDATE listing_version SET version = version + 1;
END;

-- A file whose header or loudness alone was read again changes no listing.
CREATE TRIGGER tracks_listing_au AFTER UPDATE OF path, title, artist, album, album_artist, genre, track_no, disc_no, year, duration_ms, mtime
ON tracks
WHEN new.path IS NOT old.path OR new.title IS NOT old.title OR new.artist IS NOT old.artist
	OR new.album IS NOT old.album OR new.album_artist IS NOT old.album_artist OR new.genre IS NOT old.genre
	OR new.track_no IS NOT old.track_no OR new.disc_no IS NOT old.disc_no OR new.year IS NOT old.year
	OR new.duration_ms IS NOT old.duration_ms OR new.mtime IS NOT old.mtime
BEGIN
	UPDATE listing_version SET version = version + 1;
END;
