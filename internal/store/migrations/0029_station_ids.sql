-- A station's ID is never given to another station, even after the station is removed. So a
-- favorite of a station names it by its ID alone. The table takes AUTOINCREMENT. Its next ID comes
-- after every station ID still in use, the IDs that station favorites name included.
CREATE TABLE radio_stations_new (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	name        TEXT    NOT NULL UNIQUE,
	url         TEXT    NOT NULL,
	added       INTEGER NOT NULL,
	genre       TEXT,
	codec       TEXT,
	kbps        INTEGER,
	variable    INTEGER,
	country     TEXT,
	description TEXT,
	uuid        TEXT,
	homepage    TEXT
) STRICT;

INSERT INTO radio_stations_new (id, name, url, added, genre, codec, kbps, variable, country, description, uuid, homepage)
SELECT id, name, url, added, genre, codec, kbps, variable, country, description, uuid, homepage FROM radio_stations;

DROP TABLE radio_stations;

ALTER TABLE radio_stations_new RENAME TO radio_stations;

DELETE FROM sqlite_sequence WHERE name = 'radio_stations';

INSERT INTO sqlite_sequence (name, seq) VALUES ('radio_stations', max(
	(SELECT coalesce(max(id), 0) FROM radio_stations),
	(SELECT coalesce(max(CAST(CAST(ref AS TEXT) AS INTEGER)), 0) FROM favorites WHERE kind = 'station')
));

-- A favorite of a station removed before this migration may name an ID that another station took
-- since. Such a favorite names a station that can never exist, so it stays missing as it was.
UPDATE favorites SET ref = CAST('-' || CAST(ref AS TEXT) AS BLOB)
WHERE kind = 'station' AND station_added != 0 AND EXISTS (
	SELECT 1 FROM radio_stations r
	WHERE CAST(r.id AS TEXT) = CAST(favorites.ref AS TEXT) AND r.added != favorites.station_added
);

ALTER TABLE favorites DROP COLUMN station_added;
