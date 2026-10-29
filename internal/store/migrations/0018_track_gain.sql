-- The ReplayGain data of each local file, as its tags give it. The track and album gains are in dB
-- relative to -18 LUFS, with the R128 gains of Opus files converted to that reference. The track
-- and album peaks have 1 as full scale. Each is NULL when the tags do not give it. gain_read is 1
-- once a scan has read the file's loudness tags, whether they are set or not. So each file is read
-- once rather than on every scan. Rows indexed before this migration read 0, so the next scan reads
-- the tags of their unchanged files.
ALTER TABLE tracks ADD COLUMN track_gain REAL;
ALTER TABLE tracks ADD COLUMN track_peak REAL;
ALTER TABLE tracks ADD COLUMN album_gain REAL;
ALTER TABLE tracks ADD COLUMN album_peak REAL;
ALTER TABLE tracks ADD COLUMN gain_read  INTEGER NOT NULL DEFAULT 0;

-- The ReplayGain data of each queue entry, so the player applies it without the source. Each is
-- NULL when unknown, as it is for entries queued before this migration and for radio stations.
ALTER TABLE queue ADD COLUMN track_gain REAL;
ALTER TABLE queue ADD COLUMN track_peak REAL;
ALTER TABLE queue ADD COLUMN album_gain REAL;
ALTER TABLE queue ADD COLUMN album_peak REAL;
