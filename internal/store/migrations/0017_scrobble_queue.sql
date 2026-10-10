-- The scrobbling services the user linked, such as listenbrainz or lastfm, with the name of the
-- account each one is linked to and when. It records only that a link exists, so gofi knows to
-- open the secrets store at start and gofi scrobble status can report without unlocking it. The
-- credentials themselves never live here: each one is an item in the secrets store.
CREATE TABLE scrobble_links (
	service  TEXT    PRIMARY KEY,
	username TEXT    NOT NULL DEFAULT '',
	linked   INTEGER NOT NULL
) STRICT;

-- Plays that count and wait to reach a service: listenbrainz, lastfm, or a music server by its
-- source key, such as navidrome:3. Each row holds only what the service needs to record the
-- play, never a credential. played_at is when the play started, in Unix seconds, length is the
-- track's length in milliseconds or 0 when unknown, and ref is the track's reference on its
-- server or ''. attempts counts the failed submissions, and next_try is when the next one may
-- start, in Unix seconds.
CREATE TABLE scrobble_queue (
	id        INTEGER PRIMARY KEY,
	service   TEXT    NOT NULL,
	played_at INTEGER NOT NULL,
	artist    TEXT    NOT NULL DEFAULT '',
	title     TEXT    NOT NULL DEFAULT '',
	album     TEXT    NOT NULL DEFAULT '',
	length    INTEGER NOT NULL DEFAULT 0,
	ref       TEXT    NOT NULL DEFAULT '',
	attempts  INTEGER NOT NULL DEFAULT 0,
	next_try  INTEGER NOT NULL
) STRICT;

CREATE INDEX scrobble_queue_due ON scrobble_queue (service, next_try);
