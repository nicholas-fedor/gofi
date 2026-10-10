-- Where each queue entry sits on its album, so the Now playing view can show it without the
-- source: its disc on an album of several discs, its track number on the disc, and how many
-- tracks the disc holds. Each is 0 when unknown, as it is for entries queued before this
-- migration and for radio stations.
ALTER TABLE queue ADD COLUMN disc         INTEGER NOT NULL DEFAULT 0;
ALTER TABLE queue ADD COLUMN track_number INTEGER NOT NULL DEFAULT 0;
ALTER TABLE queue ADD COLUMN track_count  INTEGER NOT NULL DEFAULT 0;
