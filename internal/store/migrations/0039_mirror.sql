-- gofi keeps a copy of each music server's album and track listings, so a page of one costs the
-- same as a page of the local files and scrolling never waits on the server. Each source's copy
-- stays its own: no listing mixes the tracks of two sources, and search still asks each server.
--
-- A copy is written under a new generation while the listings read the one before it. Once the
-- copy is whole, its generation becomes the one mirror_state names, and the rows of the one before
-- are deleted.
CREATE TABLE mirror_state (
	source TEXT    NOT NULL,
	-- kind is the listing: albums or tracks.
	kind   TEXT    NOT NULL,
	-- gen is the generation the listings read.
	gen    INTEGER NOT NULL,
	-- marker is what the server said of its library when the copy was made, which a later answer
	-- is compared with.
	marker TEXT    NOT NULL,
	-- digest sums up the albums of the copy, or of the album copy a track copy was made beside. A
	-- track copy stays while a new album copy has the same digest.
	digest TEXT    NOT NULL,
	-- synced is when the copy was made, in Unix seconds.
	synced INTEGER NOT NULL,
	PRIMARY KEY (source, kind)
) STRICT, WITHOUT ROWID;

-- The columns the album orders sort by carry the names the local albums table gives them.
CREATE TABLE mirror_albums (
	id          INTEGER PRIMARY KEY,
	source      TEXT    NOT NULL,
	gen         INTEGER NOT NULL,
	ref         BLOB    NOT NULL,
	who         TEXT    NOT NULL,
	artist_ref  TEXT    NOT NULL,
	album       TEXT    NOT NULL,
	year        INTEGER NOT NULL,
	tracks      INTEGER NOT NULL,
	duration_ms INTEGER NOT NULL,
	genre       TEXT    NOT NULL,
	-- added is when the server added the album, in Unix nanoseconds, or 0 when unknown.
	added       INTEGER NOT NULL
) STRICT;

CREATE INDEX mirror_albums_copy ON mirror_albums (source, gen, artist_ref);

-- A track keeps the snapshot the queue and the playlists keep of one, with its genre.
CREATE TABLE mirror_tracks (
	id           INTEGER PRIMARY KEY,
	gen          INTEGER NOT NULL,
	source       TEXT    NOT NULL,
	ref          BLOB    NOT NULL,
	title        TEXT    NOT NULL,
	artist       TEXT    NOT NULL,
	artist_ref   TEXT    NOT NULL,
	album        TEXT    NOT NULL,
	album_ref    TEXT    NOT NULL,
	year         INTEGER NOT NULL,
	duration_ms  INTEGER NOT NULL,
	codec        TEXT    NOT NULL,
	bit_depth    INTEGER NOT NULL,
	sample_rate  INTEGER NOT NULL,
	bitrate      INTEGER NOT NULL,
	disc         INTEGER NOT NULL,
	track_number INTEGER NOT NULL,
	track_gain   REAL,
	track_peak   REAL,
	album_gain   REAL,
	album_peak   REAL,
	genre        TEXT    NOT NULL
) STRICT;

CREATE INDEX mirror_tracks_copy ON mirror_tracks (source, gen, album_ref);
