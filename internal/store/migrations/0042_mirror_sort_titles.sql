-- A server's copy keeps the title the server sorts each album and track under, "" when it sends
-- none, beside the key worked out from it. The copies made before keep no such title, so they are
-- deleted with what the mirror said of them, and each server's lists are copied again.
ALTER TABLE mirror_albums ADD COLUMN album_sort TEXT NOT NULL DEFAULT '';
ALTER TABLE mirror_tracks ADD COLUMN title_sort TEXT NOT NULL DEFAULT '';

DELETE FROM mirror_albums;

DELETE FROM mirror_tracks;

DELETE FROM mirror_state;
