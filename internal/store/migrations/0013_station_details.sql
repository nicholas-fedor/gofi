-- What each station plays: its genre, codec, bitrate in kbps, whether that bitrate varies (1 or 0),
-- country code and description. Each column is NULL until the user gives it or the station's stream
-- reports it. A report fills only the columns still NULL, so it never overwrites what the user
-- gave.
ALTER TABLE radio_stations ADD COLUMN genre       TEXT;
ALTER TABLE radio_stations ADD COLUMN codec       TEXT;
ALTER TABLE radio_stations ADD COLUMN kbps        INTEGER;
ALTER TABLE radio_stations ADD COLUMN variable    INTEGER;
ALTER TABLE radio_stations ADD COLUMN country     TEXT;
ALTER TABLE radio_stations ADD COLUMN description TEXT;

-- The bitrate of each queue entry's file or stream in kbps, or 0 when unknown. It sits beside the
-- other format columns.
ALTER TABLE queue ADD COLUMN bitrate INTEGER NOT NULL DEFAULT 0;
