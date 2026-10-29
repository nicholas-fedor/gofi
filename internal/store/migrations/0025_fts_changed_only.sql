-- A rescan writes every column of a file whose change time moved. Its search entry needs rewriting
-- only when a column the search holds changed. A tool that rewrites files without changing their
-- tags, such as a loudness tagger, leaves those columns as they were.
DROP TRIGGER tracks_au;

CREATE TRIGGER tracks_au AFTER UPDATE OF title, artist, album, album_artist, genre ON tracks
WHEN old.title IS NOT new.title OR old.artist IS NOT new.artist OR old.album IS NOT new.album
	OR old.album_artist IS NOT new.album_artist OR old.genre IS NOT new.genre
BEGIN
	INSERT INTO tracks_fts (tracks_fts, rowid, title, artist, album, album_artist, genre)
	VALUES ('delete', old.id, old.title, old.artist, old.album, old.album_artist, old.genre);
	INSERT INTO tracks_fts (rowid, title, artist, album, album_artist, genre)
	VALUES (new.id, new.title, new.artist, new.album, new.album_artist, new.genre);
END;
