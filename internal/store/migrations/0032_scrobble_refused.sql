-- refused is when a scrobbling service last refused the link's sign-in, in Unix seconds, or NULL.
-- gofi sends such a service nothing until the user links it again, which clears it. The plays
-- that wait for it stay queued.
ALTER TABLE scrobble_links ADD COLUMN refused INTEGER;
