-- The next scan reads the tags of every MP3, MP4, and other file without Vorbis comments again. It finds sort
-- names in MP4 files, track numbers above 255, and the years of partial dates.
--
-- It also reads the tags of the files with Vorbis comments that have no year or the year 1. A date such as
-- 20230115, which yt-dlp writes, was indexed as the year 1. A file with one malformed comment was indexed with no
-- tags at all, so it has no year.
--
-- tags_read is 1 once a scan has read every tag that gofi keeps.
UPDATE tracks SET tags_read = 0 WHERE codec NOT IN ('flac', 'vorbis', 'opus') OR year < 2;
