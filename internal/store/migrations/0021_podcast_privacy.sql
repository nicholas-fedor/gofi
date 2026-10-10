-- private is 1 for a podcast whose feed address carries credentials, such as a token in its query
-- string or its path. The full address is kept in the secrets store, under podcast/<id>/feed, and
-- never in the database. Such a podcast's feed_url keeps its address without user info and query
-- string, or only its scheme and host when the token may be in its path, followed by a fragment of
-- 16 hex digits of the full address's SHA-256, which tells two such feeds apart and reveals nothing
-- of the token. Its image_url is '', its episodes' enclosure_url is '', and an episode whose feed
-- GUID is an address keeps a hash of it instead, so no address from a private feed is stored.
ALTER TABLE podcasts ADD COLUMN private INTEGER NOT NULL DEFAULT 0;
