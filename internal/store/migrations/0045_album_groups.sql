-- Files without an album artist tag are filed under the artist their folder gives them, so a
-- compilation is one album instead of one per artist. filed_artist is that artist, or "" when the
-- file's own artist files it, and filed_artist_key is the key it sorts under. A scan sets both.
--
-- who is the artist a track's album is filed under, and who_key is the key it sorts under. Every
-- query, index, and trigger reads them.
DROP TRIGGER tracks_ai;
DROP TRIGGER tracks_ad;
DROP TRIGGER tracks_au;
DROP TRIGGER tracks_albums_ai;
DROP TRIGGER tracks_albums_ad;
DROP TRIGGER tracks_albums_au_kept;
DROP TRIGGER tracks_albums_au_moved;
DROP TRIGGER tracks_listing_au;
DROP INDEX tracks_album;
DROP INDEX tracks_filed;
DROP TABLE tracks_fts;

ALTER TABLE tracks ADD COLUMN filed_artist     TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN filed_artist_key TEXT NOT NULL DEFAULT '';
ALTER TABLE tracks ADD COLUMN who TEXT NOT NULL GENERATED ALWAYS AS (
	CASE WHEN album_artist != '' THEN album_artist WHEN filed_artist != '' THEN filed_artist ELSE artist END
) VIRTUAL;
ALTER TABLE tracks ADD COLUMN who_key TEXT NOT NULL GENERATED ALWAYS AS (
	CASE WHEN album_artist != '' THEN album_artist_key WHEN filed_artist != '' THEN filed_artist_key ELSE artist_key END
) VIRTUAL;

-- The tracks of every album that has a file without an album artist, with the folder of each. The
-- inner replace leaves the characters of the path that are not separators, so rtrim cuts the path
-- after its last separator.
CREATE TEMP TABLE album_files AS
SELECT id, path, album, artist, artist_key, album_artist, album_artist_key,
	rtrim(CAST(path AS TEXT), replace(CAST(path AS TEXT), '/', '')) AS folder
FROM tracks
WHERE album IN (SELECT album FROM tracks WHERE album_artist = '' AND album != '');

CREATE INDEX temp.album_files_group ON album_files (folder, album);

-- Each folder's albums that have such a file. tagged counts the album artists the other files name,
-- and lead is the shortest artist, which is the only one the others can start with.
CREATE TEMP TABLE album_groups AS
SELECT f.folder, f.album, COUNT(DISTINCT NULLIF(f.album_artist, '')) AS tagged, MAX(f.album_artist) AS tag,
	coalesce((
		SELECT l.artist FROM album_files l
		WHERE l.folder = f.folder AND l.album = f.album AND l.album_artist = '' AND l.artist != ''
		ORDER BY length(l.artist), l.artist LIMIT 1
	), '') AS lead,
	'' AS name, '' AS name_key
FROM album_files f
GROUP BY f.folder, f.album
HAVING MIN(f.album_artist) = '';

UPDATE album_groups AS g SET name = CASE
	WHEN tagged = 1 THEN tag
	WHEN tagged > 1 THEN ''
	WHEN EXISTS (
		SELECT 1 FROM album_files f
		WHERE f.folder = g.folder AND f.album = g.album AND f.artist != '' AND f.artist != g.lead
			AND (substr(f.artist, 1, length(g.lead)) != g.lead
				OR substr(f.artist, length(g.lead) + 1, 1) GLOB '[0-9A-Za-z]'
				OR unicode(substr(f.artist, length(g.lead) + 1, 1)) > 127)
	) THEN 'Various Artists'
	ELSE lead
END;

UPDATE album_groups AS g SET name_key = coalesce((
	SELECT MIN(CASE WHEN g.tagged = 1 THEN f.album_artist_key ELSE f.artist_key END) FROM album_files f
	WHERE f.folder = g.folder AND f.album = g.album
		AND CASE WHEN g.tagged = 1 THEN f.album_artist ELSE f.artist END = g.name
), g.name);

-- The tracks whose folder files them under another artist than their own.
CREATE TEMP TABLE album_moves AS
SELECT f.id, f.path, f.artist || char(31) || f.album AS old_ref, g.name AS who, g.name_key AS who_key,
	g.name || char(31) || f.album AS new_ref
FROM album_files f JOIN album_groups g ON g.folder = f.folder AND g.album = f.album
WHERE f.album_artist = '' AND g.name != '' AND g.name != f.artist;

CREATE INDEX temp.album_moves_path ON album_moves (path);

UPDATE tracks SET filed_artist = m.who, filed_artist_key = m.who_key
FROM album_moves m WHERE m.id = tracks.id;

DELETE FROM albums;

INSERT INTO albums
SELECT t.who, t.album, MIN(t.who_key), MIN(t.album_key), MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre),
	MAX(t.mtime)
FROM tracks t
GROUP BY t.who, t.album;

UPDATE listing_version SET version = version + 1;

-- What gofi keeps of a moved track names its album by the ref the album had. Each now gets the new
-- one, so an album's plays stay with it.
UPDATE plays SET artist_ref = m.who, album_ref = m.new_ref
FROM album_moves m WHERE plays.source = 'local' AND plays.ref = m.path AND plays.album_ref = m.old_ref;

UPDATE play_counts SET album_ref = m.new_ref
FROM album_moves m
WHERE play_counts.source = 'local' AND play_counts.ref = m.path AND play_counts.album_ref = m.old_ref;

UPDATE queue SET artist_ref = m.who, album_ref = m.new_ref
FROM album_moves m WHERE queue.source = 'local' AND queue.ref = m.path AND queue.album_ref = m.old_ref;

UPDATE playlist_entries SET artist_ref = m.who, album_ref = m.new_ref
FROM album_moves m
WHERE playlist_entries.source = 'local' AND playlist_entries.ref = m.path AND playlist_entries.album_ref = m.old_ref;

UPDATE favorites SET artist_ref = m.who, album_ref = m.new_ref
FROM album_moves m
WHERE favorites.kind = 'track' AND favorites.source = 'local' AND favorites.ref = m.path
	AND favorites.album_ref = m.old_ref;

-- A favorite album moves too, unless another folder still has the album under its old ref. Several
-- favorites can become the same album, of which one stays.
CREATE TEMP TABLE favorite_moves AS
SELECT v.id, m.who, m.new_ref FROM favorites v
JOIN album_moves m ON v.ref = CAST(m.old_ref AS BLOB)
WHERE v.kind = 'album' AND v.source = 'local'
	AND NOT EXISTS (SELECT 1 FROM albums a WHERE CAST(a.who || char(31) || a.album AS BLOB) = v.ref)
GROUP BY v.id;

UPDATE OR IGNORE favorites SET ref = CAST(m.new_ref AS BLOB), artist = m.who, artist_ref = m.who, album_ref = m.new_ref
FROM favorite_moves m WHERE m.id = favorites.id;

DELETE FROM favorites WHERE id IN (
	SELECT m.id FROM favorite_moves m JOIN favorites v ON v.id = m.id WHERE v.ref != CAST(m.new_ref AS BLOB)
);

DROP TABLE favorite_moves;
DROP TABLE album_moves;
DROP TABLE album_groups;
DROP TABLE album_files;

-- An album's tracks in their order, which also groups the tracks by the artist they are filed under
-- and then by album without sorting them.
CREATE INDEX tracks_filed ON tracks (who, album, disc_no, track_no);

-- Full-text search over the tags, with the artist a track is filed under in place of its album
-- artist tag, so a search finds a compilation by the name it is listed with.
CREATE VIRTUAL TABLE tracks_fts USING fts5 (
	title, artist, album, who, genre,
	content = 'tracks',
	content_rowid = 'id',
	tokenize = 'unicode61 remove_diacritics 2',
	prefix = '2 3'
);

INSERT INTO tracks_fts (tracks_fts) VALUES ('rebuild');

CREATE TRIGGER tracks_ai AFTER INSERT ON tracks BEGIN
	INSERT INTO tracks_fts (rowid, title, artist, album, who, genre)
	VALUES (new.id, new.title, new.artist, new.album, new.who, new.genre);
END;

CREATE TRIGGER tracks_ad AFTER DELETE ON tracks BEGIN
	INSERT INTO tracks_fts (tracks_fts, rowid, title, artist, album, who, genre)
	VALUES ('delete', old.id, old.title, old.artist, old.album, old.who, old.genre);
END;

CREATE TRIGGER tracks_au AFTER UPDATE OF title, artist, album, album_artist, filed_artist, genre ON tracks
WHEN old.title IS NOT new.title OR old.artist IS NOT new.artist OR old.album IS NOT new.album
	OR old.who IS NOT new.who OR old.genre IS NOT new.genre
BEGIN
	INSERT INTO tracks_fts (tracks_fts, rowid, title, artist, album, who, genre)
	VALUES ('delete', old.id, old.title, old.artist, old.album, old.who, old.genre);
	INSERT INTO tracks_fts (rowid, title, artist, album, who, genre)
	VALUES (new.id, new.title, new.artist, new.album, new.who, new.genre);
END;

-- A new track adds to its album's totals, which saves grouping the album again on every file a
-- first scan reads.
CREATE TRIGGER tracks_albums_ai AFTER INSERT ON tracks BEGIN
	INSERT INTO albums
	VALUES (new.who, new.album, new.who_key, new.album_key, new.year, 1, new.duration_ms, new.genre, new.mtime)
	ON CONFLICT (who, album) DO UPDATE SET
		who_key = min(who_key, excluded.who_key), album_key = min(album_key, excluded.album_key),
		year = max(year, excluded.year), tracks = tracks + 1, duration_ms = duration_ms + excluded.duration_ms,
		genre = max(genre, excluded.genre), added = max(added, excluded.added);
END;

-- A deleted or changed track may have held its album's least key or its latest year, genre, or
-- change, so its album is grouped again.
CREATE TRIGGER tracks_albums_ad AFTER DELETE ON tracks BEGIN
	DELETE FROM albums WHERE who = old.who AND album = old.album;

	INSERT INTO albums
	SELECT t.who, t.album, MIN(t.who_key), MIN(t.album_key), MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre),
		MAX(t.mtime)
	FROM tracks t
	WHERE t.who = old.who AND t.album = old.album
	GROUP BY t.who, t.album;
END;

-- A track that stays in its album with the same keys and nothing smaller than it was, as one whose
-- file a tool rewrote, changes its album's totals in place. A maximum it raised is the new one.
CREATE TRIGGER tracks_albums_au_kept
AFTER UPDATE OF artist, album_artist, filed_artist, album, artist_key, album_artist_key, filed_artist_key, album_key,
	year, duration_ms, genre, mtime
ON tracks
WHEN new.who = old.who AND new.album = old.album AND new.who_key = old.who_key AND new.album_key = old.album_key
	AND new.year >= old.year AND new.genre >= old.genre AND new.mtime >= old.mtime
BEGIN
	UPDATE albums SET
		year = max(year, new.year), duration_ms = duration_ms - old.duration_ms + new.duration_ms,
		genre = max(genre, new.genre), added = max(added, new.mtime)
	WHERE who = new.who AND album = new.album;
END;

-- Any other update can move a track from one album to another, change a key, or lower what its
-- album's maximum was. So both albums are grouped again.
CREATE TRIGGER tracks_albums_au_moved
AFTER UPDATE OF artist, album_artist, filed_artist, album, artist_key, album_artist_key, filed_artist_key, album_key,
	year, duration_ms, genre, mtime
ON tracks
WHEN NOT (new.who = old.who AND new.album = old.album AND new.who_key = old.who_key AND new.album_key = old.album_key
	AND new.year >= old.year AND new.genre >= old.genre AND new.mtime >= old.mtime)
BEGIN
	DELETE FROM albums WHERE who = old.who AND album = old.album;

	INSERT INTO albums
	SELECT t.who, t.album, MIN(t.who_key), MIN(t.album_key), MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre),
		MAX(t.mtime)
	FROM tracks t
	WHERE t.who = old.who AND t.album = old.album
	GROUP BY t.who, t.album;

	DELETE FROM albums WHERE who = new.who AND album = new.album;

	INSERT INTO albums
	SELECT t.who, t.album, MIN(t.who_key), MIN(t.album_key), MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre),
		MAX(t.mtime)
	FROM tracks t
	WHERE t.who = new.who AND t.album = new.album
	GROUP BY t.who, t.album;
END;

-- A file whose header or loudness alone was read again changes no listing.
CREATE TRIGGER tracks_listing_au
AFTER UPDATE OF path, title, artist, album, album_artist, filed_artist, title_key, artist_key, album_key,
	album_artist_key, filed_artist_key, genre, track_no, disc_no, year, duration_ms, mtime
ON tracks
WHEN new.path IS NOT old.path OR new.title IS NOT old.title OR new.artist IS NOT old.artist
	OR new.album IS NOT old.album OR new.who IS NOT old.who OR new.title_key IS NOT old.title_key
	OR new.artist_key IS NOT old.artist_key OR new.album_key IS NOT old.album_key OR new.who_key IS NOT old.who_key
	OR new.genre IS NOT old.genre OR new.track_no IS NOT old.track_no OR new.disc_no IS NOT old.disc_no
	OR new.year IS NOT old.year OR new.duration_ms IS NOT old.duration_ms OR new.mtime IS NOT old.mtime
BEGIN
	UPDATE listing_version SET version = version + 1;
END;
