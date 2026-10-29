-- The Tracks view lists the local tracks by their own artist and album, ignoring ASCII case. Then
-- it lists them by disc, track number and path. An index in that order serves each page without
-- sorting every track first.
CREATE INDEX tracks_listing ON tracks (
	artist COLLATE NOCASE, artist, album COLLATE NOCASE, album, disc_no, track_no, path
);

-- The Albums and Artists views group the tracks by the artist an album is filed under, which is its
-- album artist or else its track artist. Then they group them by album. An index on that pair
-- groups them without sorting every track first.
CREATE INDEX tracks_filed ON tracks (
	CASE WHEN album_artist != '' THEN album_artist ELSE artist END, album
);
