-- gofi's own playlists. name is what the user calls the playlist. name_key is its case-folded form,
-- as Go's strings.EqualFold compares names. It keeps names unique without case, beyond ASCII too.
-- The id is never given to another playlist, so a ref to a deleted playlist finds nothing. created
-- and updated are Unix seconds.
CREATE TABLE playlists (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	name     TEXT    NOT NULL,
	name_key TEXT    NOT NULL UNIQUE,
	created  INTEGER NOT NULL,
	updated  INTEGER NOT NULL
) STRICT;

-- The entries of each playlist, at dense positions from 0. Each is stored as the queue stores an
-- entry: the key of the source that plays it, its opaque ref there, and the metadata the player
-- shows and applies without the source. A ref is never an address: a podcast episode is its episode
-- ID, and radio stations, whose refs are stream addresses, are not kept. Each metadata column is ''
-- or 0 when unknown, and each gain is NULL when unknown. added is Unix seconds.
CREATE TABLE playlist_entries (
	id           INTEGER PRIMARY KEY,
	playlist_id  INTEGER NOT NULL REFERENCES playlists (id) ON DELETE CASCADE,
	position     INTEGER NOT NULL,
	source       TEXT    NOT NULL,
	ref          BLOB    NOT NULL,
	title        TEXT    NOT NULL,
	artist       TEXT    NOT NULL DEFAULT '',
	album        TEXT    NOT NULL DEFAULT '',
	album_ref    TEXT    NOT NULL DEFAULT '',
	year         INTEGER NOT NULL DEFAULT 0,
	duration_ms  INTEGER NOT NULL DEFAULT 0,
	codec        TEXT    NOT NULL DEFAULT '',
	bit_depth    INTEGER NOT NULL DEFAULT 0,
	sample_rate  INTEGER NOT NULL DEFAULT 0,
	bitrate      INTEGER NOT NULL DEFAULT 0,
	disc         INTEGER NOT NULL DEFAULT 0,
	track_number INTEGER NOT NULL DEFAULT 0,
	track_count  INTEGER NOT NULL DEFAULT 0,
	track_gain   REAL,
	track_peak   REAL,
	album_gain   REAL,
	album_peak   REAL,
	added        INTEGER NOT NULL,
	UNIQUE (playlist_id, position)
) STRICT;
