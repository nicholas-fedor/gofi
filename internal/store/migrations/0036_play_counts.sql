-- The play count of each item the history heard: how many of its plays counted and when the last
-- of them started, in Unix seconds. An item is the key of its source and its opaque ref there, as
-- the plays keep them, and an item whose plays keep no ref has no count. The history adds to the
-- count with each play it keeps, so a count outlives the oldest plays the history deletes.
CREATE TABLE play_counts (
	source TEXT    NOT NULL,
	ref    BLOB    NOT NULL,
	plays  INTEGER NOT NULL,
	last   INTEGER NOT NULL,
	PRIMARY KEY (source, ref)
) STRICT, WITHOUT ROWID;

-- The counts start from the plays the history kept.
INSERT INTO play_counts (source, ref, plays, last)
	SELECT source, ref, count(*), max(started) FROM plays WHERE length(ref) > 0 GROUP BY source, ref;
