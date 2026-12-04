-- A station picked from radio-browser.info keeps the link to its logo, which shows in the cover's
-- place while its stream names no art of its own.
ALTER TABLE radio_stations ADD COLUMN logo TEXT;
