-- The podcasts the user subscribed to, by their feed address. Each row keeps what its feed said
-- about itself when it was last fetched. etag and last_modified are the validators the server sent
-- with the feed, so a refresh asks for the feed only when it changed. Both are '' when the server
-- sent none. added and refreshed are Unix seconds.
CREATE TABLE podcasts (
	id            INTEGER PRIMARY KEY,
	feed_url      TEXT    NOT NULL UNIQUE,
	title         TEXT    NOT NULL,
	author        TEXT    NOT NULL DEFAULT '',
	image_url     TEXT    NOT NULL DEFAULT '',
	added         INTEGER NOT NULL,
	refreshed     INTEGER NOT NULL DEFAULT 0,
	etag          TEXT    NOT NULL DEFAULT '',
	last_modified TEXT    NOT NULL DEFAULT ''
) STRICT;

-- The episodes of each podcast, by the GUID its feed gives each one, or its enclosure address when
-- the feed gives none. published is Unix seconds, or 0 when the feed gives no date. duration_ms and
-- size are 0 when the feed does not say. position_ms is how far the user played the episode, and
-- finished is 1 once it played to its end. A refresh updates what the feed says and keeps both. It
-- also keeps the episodes that left the feed.
CREATE TABLE episodes (
	id             INTEGER PRIMARY KEY,
	podcast_id     INTEGER NOT NULL REFERENCES podcasts (id) ON DELETE CASCADE,
	guid           TEXT    NOT NULL,
	title          TEXT    NOT NULL,
	published      INTEGER NOT NULL DEFAULT 0,
	duration_ms    INTEGER NOT NULL DEFAULT 0,
	enclosure_url  TEXT    NOT NULL,
	enclosure_type TEXT    NOT NULL DEFAULT '',
	size           INTEGER NOT NULL DEFAULT 0,
	description    TEXT    NOT NULL DEFAULT '',
	position_ms    INTEGER NOT NULL DEFAULT 0,
	finished       INTEGER NOT NULL DEFAULT 0,
	UNIQUE (podcast_id, guid)
) STRICT;

CREATE INDEX episodes_newest ON episodes (podcast_id, published DESC);
