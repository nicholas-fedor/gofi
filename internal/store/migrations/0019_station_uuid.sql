-- The radio-browser.info ID of each station picked from the directory, which is its stationuuid in
-- lower case. With it, a play of the station tells the directory it was started, and the station's
-- details can be fetched again. It is NULL for a station added by its stream URL or from a
-- playlist.
ALTER TABLE radio_stations ADD COLUMN uuid TEXT;

-- The station's web site, as the directory lists it, or NULL when unknown.
ALTER TABLE radio_stations ADD COLUMN homepage TEXT;
