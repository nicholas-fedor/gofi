-- Internet radio stations the user added, by name, with their stream URL.
CREATE TABLE radio_stations (
	id    INTEGER PRIMARY KEY,
	name  TEXT    NOT NULL UNIQUE,
	url   TEXT    NOT NULL,
	added INTEGER NOT NULL
) STRICT;
