-- Details a source needs that are not credentials, such as a Jellyfin user ID or a Plex
-- server's address, as a JSON object of strings.
ALTER TABLE sources ADD COLUMN extra TEXT NOT NULL DEFAULT '{}';
