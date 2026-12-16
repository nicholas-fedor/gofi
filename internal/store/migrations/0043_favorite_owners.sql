-- The sources whose servers own the favorites of their own tracks, albums and artists. A source is
-- listed once gofi first synced its favorites with its server, which marks there every favorite gofi
-- kept of its items before.
CREATE TABLE favorite_owners (
    source TEXT PRIMARY KEY
) STRICT, WITHOUT ROWID;
