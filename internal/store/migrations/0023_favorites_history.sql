-- The favorites: tracks, albums, artists and radio stations the user marked, from any source.
-- Each is identified by its kind, the key of its source and its opaque ref there, and keeps a
-- snapshot of what gofi shows of it, so the favorites list without asking their sources. A ref is
-- never an address: a track is its ref in the queue, a podcast episode its episode ID, an album
-- its source's album ref, an artist its source's artist ref or its name, and a station its ID in
-- radio_stations, whose added time station_added keeps, so a station that later takes a reused ID
-- is not taken for it. station_added is 0 for the other kinds. Each metadata column is '' or 0
-- when unknown. added is Unix seconds.
CREATE TABLE favorites (
	id            INTEGER PRIMARY KEY,
	kind          TEXT    NOT NULL CHECK (kind IN ('track', 'album', 'artist', 'station')),
	source        TEXT    NOT NULL,
	ref           BLOB    NOT NULL,
	title         TEXT    NOT NULL,
	artist        TEXT    NOT NULL DEFAULT '',
	album         TEXT    NOT NULL DEFAULT '',
	album_ref     TEXT    NOT NULL DEFAULT '',
	year          INTEGER NOT NULL DEFAULT 0,
	duration_ms   INTEGER NOT NULL DEFAULT 0,
	station_added INTEGER NOT NULL DEFAULT 0,
	added         INTEGER NOT NULL,
	UNIQUE (kind, source, ref)
) STRICT;

-- Lists the favorites of a kind newest first.
CREATE INDEX favorites_by_added ON favorites (kind, added, id);

-- The plays: each time an entry was heard long enough to count, newest with the highest id. A
-- play keeps the key of its source, its opaque ref there and a snapshot of what gofi showed of
-- it. A ref is never an address: a station's play keeps the station's ID in radio_stations, or ''
-- for a station the user did not add, with the station's name as its title and stream_title the
-- title its stream named when the play counted. Any other ref that is an address is kept as ''.
-- started is when the play was first heard, in Unix seconds, and heard_ms how long it had been
-- heard when it counted. gofi keeps the newest 10000 plays and deletes older ones as new ones
-- arrive.
CREATE TABLE plays (
	id           INTEGER PRIMARY KEY,
	source       TEXT    NOT NULL,
	ref          BLOB    NOT NULL,
	title        TEXT    NOT NULL,
	artist       TEXT    NOT NULL DEFAULT '',
	album        TEXT    NOT NULL DEFAULT '',
	album_ref    TEXT    NOT NULL DEFAULT '',
	year         INTEGER NOT NULL DEFAULT 0,
	duration_ms  INTEGER NOT NULL DEFAULT 0,
	stream_title TEXT    NOT NULL DEFAULT '',
	started      INTEGER NOT NULL,
	heard_ms     INTEGER NOT NULL
) STRICT;

-- Finds the last play of an item.
CREATE INDEX plays_by_item ON plays (source, ref, id);
