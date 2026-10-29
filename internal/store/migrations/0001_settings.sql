-- Settings are typed in code. The database stores each value as text keyed by its name. It keeps
-- keys it does not recognize, so that an older gofi does not drop a newer one's settings.
CREATE TABLE settings (
	key        TEXT PRIMARY KEY,
	value      TEXT NOT NULL,
	updated_at INTEGER NOT NULL
) STRICT;
