-- The listings sort names by a key: the name's sort tag where the file has one, such as ARTISTSORT,
-- or else the name without a leading article, so "The Beatles" sorts under B. The *_sort columns
-- keep each file's sort tags, "" when it has none, and the *_key columns the keys gofi works out
-- from them. Until a scan reads the tags of the files indexed before, each key is the name itself.
--
-- tags_read is 1 once a scan has read the file's loudness and sort tags, so each file indexed before
-- is read again once by the next scan.
DROP TRIGGER tracks_albums_ai;
DROP TRIGGER tracks_albums_ad;
DROP TRIGGER tracks_albums_au_kept;
DROP TRIGGER tracks_albums_au_moved;
DROP TRIGGER tracks_listing_au;
DROP INDEX tracks_listing;
DROP TABLE albums;

ALTER TABLE tracks ADD COLUMN title_sort        TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN artist_sort       TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN album_sort        TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN album_artist_sort TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN title_key         TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN artist_key        TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN album_key         TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN album_artist_key  TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks RENAME COLUMN gain_read TO tags_read;

UPDATE tracks SET title_key = title, artist_key = artist, album_key = album, album_artist_key = album_artist,
	tags_read = 0;

-- The Tracks view lists the tracks by their artist's key and then their album's, with the tracks
-- without an artist last. The index serves each page in that order without sorting every track.
CREATE INDEX tracks_listing ON tracks (
	artist = '', artist_key COLLATE NOCASE, artist_key, artist, album_key COLLATE NOCASE, album_key, album,
	disc_no, track_no, path
);

-- An album sorts under the least key of its tracks, for the artist it is filed under and for its
-- title, so an album whose tracks disagree still sorts the same way each time.
CREATE TABLE albums (
	who         TEXT    NOT NULL,
	album       TEXT    NOT NULL,
	who_key     TEXT    NOT NULL,
	album_key   TEXT    NOT NULL,
	year        INTEGER NOT NULL,
	tracks      INTEGER NOT NULL,
	duration_ms INTEGER NOT NULL,
	genre       TEXT    NOT NULL,
	added       INTEGER NOT NULL,
	PRIMARY KEY (who, album)
) STRICT, WITHOUT ROWID;

CREATE INDEX albums_added ON albums (added DESC);

INSERT INTO albums
SELECT CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END, t.album,
	MIN(CASE WHEN t.album_artist != '' THEN t.album_artist_key ELSE t.artist_key END), MIN(t.album_key),
	MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
FROM tracks t
GROUP BY 1, 2;

-- A new track adds to its album's totals, which saves grouping the album again on every file a
-- first scan reads.
CREATE TRIGGER tracks_albums_ai AFTER INSERT ON tracks BEGIN
	INSERT INTO albums
	VALUES (CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END, new.album,
		CASE WHEN new.album_artist != '' THEN new.album_artist_key ELSE new.artist_key END, new.album_key,
		new.year, 1, new.duration_ms, new.genre, new.mtime)
	ON CONFLICT (who, album) DO UPDATE SET
		who_key = min(who_key, excluded.who_key), album_key = min(album_key, excluded.album_key),
		year = max(year, excluded.year), tracks = tracks + 1, duration_ms = duration_ms + excluded.duration_ms,
		genre = max(genre, excluded.genre), added = max(added, excluded.added);
END;

-- A deleted or changed track may have held its album's least key or its latest year, genre or
-- change, so its album is grouped again.
CREATE TRIGGER tracks_albums_ad AFTER DELETE ON tracks BEGIN
	DELETE FROM albums
	WHERE who = CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END AND album = old.album;

	INSERT INTO albums
	SELECT CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END, t.album,
		MIN(CASE WHEN t.album_artist != '' THEN t.album_artist_key ELSE t.artist_key END), MIN(t.album_key),
		MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
	FROM tracks t
	WHERE CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END =
		CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END
		AND t.album = old.album
	GROUP BY 1, 2;
END;

-- A track that stays in its album with the same keys and nothing smaller than it was, as one whose
-- file a tool rewrote, changes its album's totals in place: a maximum it raised is the new one.
CREATE TRIGGER tracks_albums_au_kept
AFTER UPDATE OF artist, album_artist, album, artist_key, album_artist_key, album_key, year, duration_ms, genre,
	mtime
ON tracks
WHEN (CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END) = (CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END)
	AND new.album = old.album
	AND (CASE WHEN new.album_artist != '' THEN new.album_artist_key ELSE new.artist_key END) = (CASE WHEN old.album_artist != '' THEN old.album_artist_key ELSE old.artist_key END)
	AND new.album_key = old.album_key
	AND new.year >= old.year AND new.genre >= old.genre AND new.mtime >= old.mtime
BEGIN
	UPDATE albums SET
		year = max(year, new.year), duration_ms = duration_ms - old.duration_ms + new.duration_ms,
		genre = max(genre, new.genre), added = max(added, new.mtime)
	WHERE who = CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END AND album = new.album;
END;

-- Any other update can move a track from one album to another, change a key, or lower what its
-- album's maximum was. So both albums are grouped again.
CREATE TRIGGER tracks_albums_au_moved
AFTER UPDATE OF artist, album_artist, album, artist_key, album_artist_key, album_key, year, duration_ms, genre,
	mtime
ON tracks
WHEN NOT ((CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END) = (CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END)
	AND new.album = old.album
	AND (CASE WHEN new.album_artist != '' THEN new.album_artist_key ELSE new.artist_key END) = (CASE WHEN old.album_artist != '' THEN old.album_artist_key ELSE old.artist_key END)
	AND new.album_key = old.album_key
	AND new.year >= old.year AND new.genre >= old.genre AND new.mtime >= old.mtime)
BEGIN
	DELETE FROM albums
	WHERE who = CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END AND album = old.album;

	INSERT INTO albums
	SELECT CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END, t.album,
		MIN(CASE WHEN t.album_artist != '' THEN t.album_artist_key ELSE t.artist_key END), MIN(t.album_key),
		MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
	FROM tracks t
	WHERE CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END =
		CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END
		AND t.album = old.album
	GROUP BY 1, 2;

	DELETE FROM albums
	WHERE who = CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END AND album = new.album;

	INSERT INTO albums
	SELECT CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END, t.album,
		MIN(CASE WHEN t.album_artist != '' THEN t.album_artist_key ELSE t.artist_key END), MIN(t.album_key),
		MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
	FROM tracks t
	WHERE CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END =
		CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END
		AND t.album = new.album
	GROUP BY 1, 2;
END;

-- A file whose header or loudness alone was read again changes no listing.
CREATE TRIGGER tracks_listing_au
AFTER UPDATE OF path, title, artist, album, album_artist, title_key, artist_key, album_key, album_artist_key, genre,
	track_no, disc_no, year, duration_ms, mtime
ON tracks
WHEN new.path IS NOT old.path OR new.title IS NOT old.title OR new.artist IS NOT old.artist
	OR new.album IS NOT old.album OR new.album_artist IS NOT old.album_artist
	OR new.title_key IS NOT old.title_key OR new.artist_key IS NOT old.artist_key
	OR new.album_key IS NOT old.album_key OR new.album_artist_key IS NOT old.album_artist_key
	OR new.genre IS NOT old.genre OR new.track_no IS NOT old.track_no OR new.disc_no IS NOT old.disc_no
	OR new.year IS NOT old.year OR new.duration_ms IS NOT old.duration_ms OR new.mtime IS NOT old.mtime
BEGIN
	UPDATE listing_version SET version = version + 1;
END;

-- A server's copy sorts by keys too. Until the keeper copies a server again, each key is the name.
ALTER TABLE mirror_albums ADD COLUMN who_key   TEXT NOT NULL DEFAULT '';
ALTER TABLE mirror_albums ADD COLUMN album_key TEXT NOT NULL DEFAULT '';
ALTER TABLE mirror_tracks ADD COLUMN title_key  TEXT NOT NULL DEFAULT '';
ALTER TABLE mirror_tracks ADD COLUMN artist_key TEXT NOT NULL DEFAULT '';
ALTER TABLE mirror_tracks ADD COLUMN album_key  TEXT NOT NULL DEFAULT '';

UPDATE mirror_albums SET who_key = who, album_key = album;
UPDATE mirror_tracks SET title_key = title, artist_key = artist, album_key = album;
