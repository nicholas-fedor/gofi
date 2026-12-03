-- The Tracks view lists the tracks without an artist after every other track, so it opens on
-- tagged music rather than on untagged files. The listing index leads with that test, so it serves
-- each page in the new order without sorting every track first.
DROP INDEX tracks_listing;
CREATE INDEX tracks_listing ON tracks (
	artist = '', artist COLLATE NOCASE, artist, album COLLATE NOCASE, album, disc_no, track_no, path
);
