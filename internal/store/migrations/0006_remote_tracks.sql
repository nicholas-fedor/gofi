-- Tracks from remote sources share the library with local files. source_id is 0 for local
-- files and the sources row otherwise. ref is the item's ID on its server. Remote tracks get a
-- path of "source:<id>/<ref>" so the unique path still identifies every track.
ALTER TABLE tracks ADD COLUMN source_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tracks ADD COLUMN ref TEXT NOT NULL DEFAULT '';

CREATE INDEX tracks_source ON tracks (source_id);

-- The server software a source reported when it was added, such as navidrome, which names it
-- in the interface.
ALTER TABLE sources ADD COLUMN server TEXT NOT NULL DEFAULT '';
