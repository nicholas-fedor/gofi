-- Media servers are browsed live, so the library holds local files only.

-- Remote songs leave the library. The delete trigger would update the full-text index once per
-- row, so it is dropped for the delete, and the index is rebuilt from the remaining rows instead.
DROP TRIGGER tracks_ad;

DELETE FROM tracks WHERE source_id != 0;

CREATE TRIGGER tracks_ad AFTER DELETE ON tracks BEGIN
	INSERT INTO tracks_fts (tracks_fts, rowid, title, artist, album, album_artist, genre)
	VALUES ('delete', old.id, old.title, old.artist, old.album, old.album_artist, old.genre);
END;

INSERT INTO tracks_fts (tracks_fts) VALUES ('rebuild');

-- A column cannot be dropped while an index covers it.
DROP INDEX tracks_source;

ALTER TABLE tracks DROP COLUMN ref;
ALTER TABLE tracks DROP COLUMN source_id;

-- Sources keep their IDs, and AUTOINCREMENT never gives a removed source's ID to another one.
-- Queue entries and secret items name a source by its ID, so a reused ID would hand them to the
-- wrong source. Nothing reads the last scan time, so that column goes.
CREATE TABLE sources_new (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	kind     TEXT    NOT NULL,
	name     TEXT    NOT NULL UNIQUE,
	url      TEXT    NOT NULL,
	username TEXT    NOT NULL DEFAULT '',
	fields   TEXT    NOT NULL DEFAULT '',
	added    INTEGER NOT NULL,
	server   TEXT    NOT NULL DEFAULT '',
	extra    TEXT    NOT NULL DEFAULT '{}'
) STRICT;

INSERT INTO sources_new (id, kind, name, url, username, fields, added, server, extra)
SELECT id, kind, name, url, username, fields, added, server, extra FROM sources;

DROP TABLE sources;

ALTER TABLE sources_new RENAME TO sources;

-- The next ID comes after every ID still in use, including the IDs of sources removed earlier
-- whose songs are still queued under keys such as navidrome:3.
DELETE FROM sqlite_sequence WHERE name = 'sources';

INSERT INTO sqlite_sequence (name, seq) VALUES ('sources', max(
	(SELECT coalesce(max(id), 0) FROM sources),
	(SELECT coalesce(max(CAST(substr(source, instr(source, ':') + 1) AS INTEGER)), 0)
		FROM queue WHERE instr(source, ':') > 0)
));
