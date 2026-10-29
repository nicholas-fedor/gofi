-- How each local file is encoded, as its stream header declares it, for display. stream_codec names
-- the codec in upper case, such as ALAC or AAC inside an M4A file. codec names the decoder that
-- plays the file. bit_depth and sample_rate are NULL when the header does not give them, such as
-- the bit depth of an MP3. All three are NULL when the header was not recognized. probed is 1 once
-- a scan has read the header, whether it was recognized or not. So each file is probed once rather
-- than on every scan. Rows indexed before this migration read 0, so the next scan probes them.
ALTER TABLE tracks ADD COLUMN stream_codec TEXT;
ALTER TABLE tracks ADD COLUMN bit_depth    INTEGER;
ALTER TABLE tracks ADD COLUMN sample_rate  INTEGER;
ALTER TABLE tracks ADD COLUMN probed       INTEGER NOT NULL DEFAULT 0;

-- The full-text index holds only the tags, so the update trigger fires only when a tag is set.
-- Recording a file's format then leaves the index alone.
DROP TRIGGER tracks_au;

CREATE TRIGGER tracks_au AFTER UPDATE OF title, artist, album, album_artist, genre ON tracks BEGIN
	INSERT INTO tracks_fts (tracks_fts, rowid, title, artist, album, album_artist, genre)
	VALUES ('delete', old.id, old.title, old.artist, old.album, old.album_artist, old.genre);
	INSERT INTO tracks_fts (rowid, title, artist, album, album_artist, genre)
	VALUES (new.id, new.title, new.artist, new.album, new.album_artist, new.genre);
END;
