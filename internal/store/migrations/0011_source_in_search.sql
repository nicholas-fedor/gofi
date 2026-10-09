-- Whether a search of every source asks this one, as 1 or 0. A server that mirrors another
-- source, such as a Plex library of the same files, can be left out. Every source starts in.
ALTER TABLE sources ADD COLUMN in_search INTEGER NOT NULL DEFAULT 1;
