-- Every account's source key is its kind and its ID, such as subsonic:3. That holds whatever
-- software its server runs. The key of a Subsonic-compatible server named the software instead,
-- such as navidrome:3. So the queue, gofi's own playlists, the favorites, the plays and the plays
-- waiting for a server move to the new key. The software stays in sources.server, which the sources
-- show. The key of an account removed earlier names no account and stays as it is.

UPDATE queue SET source = (
	SELECT kind || ':' || id FROM sources WHERE server NOT IN ('', kind) AND queue.source = server || ':' || id
)
WHERE source IN (SELECT server || ':' || id FROM sources WHERE server NOT IN ('', kind));

UPDATE queue SET from_source = (
	SELECT kind || ':' || id FROM sources WHERE server NOT IN ('', kind) AND queue.from_source = server || ':' || id
)
WHERE from_source IN (SELECT server || ':' || id FROM sources WHERE server NOT IN ('', kind));

UPDATE playlist_entries SET source = (
	SELECT kind || ':' || id FROM sources WHERE server NOT IN ('', kind) AND playlist_entries.source = server || ':' || id
)
WHERE source IN (SELECT server || ':' || id FROM sources WHERE server NOT IN ('', kind));

UPDATE favorites SET source = (
	SELECT kind || ':' || id FROM sources WHERE server NOT IN ('', kind) AND favorites.source = server || ':' || id
)
WHERE source IN (SELECT server || ':' || id FROM sources WHERE server NOT IN ('', kind));

UPDATE plays SET source = (
	SELECT kind || ':' || id FROM sources WHERE server NOT IN ('', kind) AND plays.source = server || ':' || id
)
WHERE source IN (SELECT server || ':' || id FROM sources WHERE server NOT IN ('', kind));

UPDATE scrobble_queue SET service = (
	SELECT kind || ':' || id FROM sources WHERE server NOT IN ('', kind) AND scrobble_queue.service = server || ':' || id
)
WHERE service IN (SELECT server || ':' || id FROM sources WHERE server NOT IN ('', kind));
