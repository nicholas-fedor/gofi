-- When the server added each copied track, in Unix nanoseconds, or 0 when the server does not say,
-- so a copy lists its tracks by that too.
ALTER TABLE mirror_tracks ADD COLUMN added INTEGER NOT NULL DEFAULT 0;

-- The track copies made before hold no such time. They are deleted, so each server's tracks are
-- copied again with it. The album copies stay.
DELETE FROM mirror_tracks;

DELETE FROM mirror_state WHERE kind = 'tracks';
