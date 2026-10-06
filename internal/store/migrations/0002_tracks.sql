-- The local library. path holds the raw file path bytes, so names that are not valid UTF-8
-- survive. size and mtime let a rescan skip unchanged files.
CREATE TABLE tracks (
	id           INTEGER PRIMARY KEY,
	root         TEXT    NOT NULL,
	path         BLOB    NOT NULL UNIQUE,
	size         INTEGER NOT NULL,
	mtime        INTEGER NOT NULL,
	codec        TEXT    NOT NULL,
	title        TEXT    NOT NULL,
	artist       TEXT    NOT NULL DEFAULT '',
	album        TEXT    NOT NULL DEFAULT '',
	album_artist TEXT    NOT NULL DEFAULT '',
	genre        TEXT    NOT NULL DEFAULT '',
	track_no     INTEGER NOT NULL DEFAULT 0,
	disc_no      INTEGER NOT NULL DEFAULT 0,
	year         INTEGER NOT NULL DEFAULT 0,
	duration_ms  INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX tracks_root ON tracks (root);
CREATE INDEX tracks_album ON tracks (album_artist, album, disc_no, track_no);

-- Full-text search over the tags. remove_diacritics lets "bjork" find "Björk", and the prefix
-- indexes make search-as-you-type fast.
CREATE VIRTUAL TABLE tracks_fts USING fts5 (
	title, artist, album, album_artist, genre,
	content = 'tracks',
	content_rowid = 'id',
	tokenize = 'unicode61 remove_diacritics 2',
	prefix = '2 3'
);

CREATE TRIGGER tracks_ai AFTER INSERT ON tracks BEGIN
	INSERT INTO tracks_fts (rowid, title, artist, album, album_artist, genre)
	VALUES (new.id, new.title, new.artist, new.album, new.album_artist, new.genre);
END;

CREATE TRIGGER tracks_ad AFTER DELETE ON tracks BEGIN
	INSERT INTO tracks_fts (tracks_fts, rowid, title, artist, album, album_artist, genre)
	VALUES ('delete', old.id, old.title, old.artist, old.album, old.album_artist, old.genre);
END;

CREATE TRIGGER tracks_au AFTER UPDATE ON tracks BEGIN
	INSERT INTO tracks_fts (tracks_fts, rowid, title, artist, album, album_artist, genre)
	VALUES ('delete', old.id, old.title, old.artist, old.album, old.album_artist, old.genre);
	INSERT INTO tracks_fts (rowid, title, artist, album, album_artist, genre)
	VALUES (new.id, new.title, new.artist, new.album, new.album_artist, new.genre);
END;
