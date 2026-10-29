-- The Albums and Artists views list the local albums. Rather than group every track for each page,
-- they read the albums table, which holds each album's totals. An album's key is its title and the
-- artist it is filed under: its album artist, or else its track artist. The triggers below keep the
-- table in step with the tracks.
CREATE TABLE albums (
	who         TEXT    NOT NULL,
	album       TEXT    NOT NULL,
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
	MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
FROM tracks t
GROUP BY 1, 2;

-- A new track adds to its album's totals, which saves grouping the album again on every file a
-- first scan reads.
CREATE TRIGGER tracks_albums_ai AFTER INSERT ON tracks BEGIN
	INSERT INTO albums
	VALUES (CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END, new.album,
		new.year, 1, new.duration_ms, new.genre, new.mtime)
	ON CONFLICT (who, album) DO UPDATE SET
		year = max(year, excluded.year), tracks = tracks + 1, duration_ms = duration_ms + excluded.duration_ms,
		genre = max(genre, excluded.genre), added = max(added, excluded.added);
END;

-- A deleted or changed track may have held its album's latest year, genre or change, so its
-- album is grouped again.
CREATE TRIGGER tracks_albums_ad AFTER DELETE ON tracks BEGIN
	DELETE FROM albums
	WHERE who = CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END AND album = old.album;

	INSERT INTO albums
	SELECT CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END, t.album,
		MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
	FROM tracks t
	WHERE CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END =
		CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END
		AND t.album = old.album
	GROUP BY 1, 2;
END;

-- A track that stays in its album with nothing smaller than it was, as one whose file a tool
-- rewrote, changes its album's totals in place: a maximum it raised is the new one.
CREATE TRIGGER tracks_albums_au_kept AFTER UPDATE OF artist, album_artist, album, year, duration_ms, genre, mtime
ON tracks
WHEN (CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END) = (CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END)
	AND new.album = old.album AND new.year >= old.year AND new.genre >= old.genre AND new.mtime >= old.mtime
BEGIN
	UPDATE albums SET
		year = max(year, new.year), duration_ms = duration_ms - old.duration_ms + new.duration_ms,
		genre = max(genre, new.genre), added = max(added, new.mtime)
	WHERE who = CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END AND album = new.album;
END;

-- Any other update can move a track from one album to another or lower what its album's maximum
-- was. So both albums are grouped again.
CREATE TRIGGER tracks_albums_au_moved AFTER UPDATE OF artist, album_artist, album, year, duration_ms, genre, mtime
ON tracks
WHEN NOT ((CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END) = (CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END) AND new.album = old.album AND new.year >= old.year AND new.genre >= old.genre AND new.mtime >= old.mtime)
BEGIN
	DELETE FROM albums
	WHERE who = CASE WHEN old.album_artist != '' THEN old.album_artist ELSE old.artist END AND album = old.album;

	INSERT INTO albums
	SELECT CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END, t.album,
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
		MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)
	FROM tracks t
	WHERE CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END =
		CASE WHEN new.album_artist != '' THEN new.album_artist ELSE new.artist END
		AND t.album = new.album
	GROUP BY 1, 2;
END;
