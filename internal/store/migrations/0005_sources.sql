-- Remote sources the user added, such as a Navidrome server. Credentials never live here: each
-- credential field is an item in the secrets store, named after the source's id.
CREATE TABLE sources (
	id       INTEGER PRIMARY KEY,
	kind     TEXT    NOT NULL,
	name     TEXT    NOT NULL UNIQUE,
	url      TEXT    NOT NULL,
	username TEXT    NOT NULL DEFAULT '',
	fields   TEXT    NOT NULL DEFAULT '',
	added    INTEGER NOT NULL
) STRICT;
