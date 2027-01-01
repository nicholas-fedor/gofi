-- library_revision is the revision at which a source began to give its library to its user, or 0 for a source that
-- always gave one library.
--
-- What gofi keeps from a source has the revision it came from, and belongs to an earlier library when that is lower.
-- The rows kept before this migration start at 0, like the sources, so each still belongs to its source.
ALTER TABLE sources ADD COLUMN library_revision INTEGER NOT NULL DEFAULT 0;

-- The revision of the source a play was streamed from.
ALTER TABLE scrobble_queue ADD COLUMN revision INTEGER NOT NULL DEFAULT 0;

-- The library_revision of the source when the play counted or the favorite was marked.
ALTER TABLE play_counts ADD COLUMN library_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE favorites ADD COLUMN library_revision INTEGER NOT NULL DEFAULT 0;
