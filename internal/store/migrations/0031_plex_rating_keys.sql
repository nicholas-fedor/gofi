-- A Plex track's ref is its rating key, which stays while the track's file moves. Plex tracks
-- were saved by their file's part key, such as /library/parts/330/1700000000/file.flac, which a
-- moved file leaves stale. So the rows saved by part key go from the queue, gofi's playlists, the
-- favorites, the plays and the server's waiting reports. A Plex account's key is plex and its ID,
-- such as plex:2. Last.fm and ListenBrainz scrobbles of a Plex track stay, since they name the
-- track by its title.

CREATE TEMP TABLE plex_parts AS
	SELECT seq FROM queue WHERE source GLOB 'plex:*' AND CAST(ref AS TEXT) GLOB '/library/parts/*';

-- A dropped current entry gives way to the next kept entry in play order, from its start. When
-- none follows, a repeating queue starts again from its first kept entry, and any other queue has
-- no current entry.
UPDATE player_state SET
	current_seq = coalesce(
		(SELECT seq FROM queue
			WHERE seq NOT IN (SELECT seq FROM plex_parts)
				AND play_pos > (SELECT play_pos FROM queue WHERE seq = player_state.current_seq)
			ORDER BY play_pos LIMIT 1),
		(SELECT seq FROM queue
			WHERE player_state.repeat_mode <> 0 AND seq NOT IN (SELECT seq FROM plex_parts)
			ORDER BY play_pos LIMIT 1),
		0),
	position_ms = 0
WHERE current_seq IN (SELECT seq FROM plex_parts);

DELETE FROM queue WHERE seq IN (SELECT seq FROM plex_parts);

DROP TABLE plex_parts;

-- The current entry is saved as its place in the queue's order, counted from 1, so the entries
-- are numbered again from 1. Each first takes its new number negated, which no entry holds.
CREATE TEMP TABLE queue_places AS
	SELECT seq, row_number() OVER (ORDER BY seq) AS place FROM queue;

UPDATE player_state SET current_seq = coalesce(
	(SELECT place FROM queue_places WHERE queue_places.seq = player_state.current_seq), 0);

UPDATE queue SET seq = -(SELECT place FROM queue_places WHERE queue_places.seq = queue.seq);

UPDATE queue SET seq = -seq;

DROP TABLE queue_places;

DELETE FROM playlist_entries WHERE source GLOB 'plex:*' AND CAST(ref AS TEXT) GLOB '/library/parts/*';

-- A playlist's entries sit at dense positions from 0, so the ones left are numbered again. Each
-- first takes its new position p as -1-p, which no entry holds.
UPDATE playlist_entries SET position = -1 - ranked.place
FROM (SELECT id, row_number() OVER (PARTITION BY playlist_id ORDER BY position) - 1 AS place
	FROM playlist_entries) AS ranked
WHERE playlist_entries.id = ranked.id;

UPDATE playlist_entries SET position = -1 - position WHERE position < 0;

DELETE FROM favorites WHERE source GLOB 'plex:*' AND CAST(ref AS TEXT) GLOB '/library/parts/*';

DELETE FROM plays WHERE source GLOB 'plex:*' AND CAST(ref AS TEXT) GLOB '/library/parts/*';

DELETE FROM scrobble_queue WHERE service GLOB 'plex:*' AND ref GLOB '/library/parts/*';
