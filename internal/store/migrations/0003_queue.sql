-- The saved queue. seq keeps the order entries were added in, which shuffle off returns to.
-- play_pos is the play order. ref holds raw bytes because local refs are file paths.
CREATE TABLE queue (
	seq      INTEGER PRIMARY KEY,
	play_pos INTEGER NOT NULL UNIQUE,
	source   TEXT    NOT NULL,
	ref      BLOB    NOT NULL,
	title    TEXT    NOT NULL
) STRICT;

-- The saved transport state. There is only ever one row.
CREATE TABLE player_state (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	current_seq INTEGER NOT NULL,
	position_ms INTEGER NOT NULL,
	volume      REAL    NOT NULL,
	repeat_mode INTEGER NOT NULL,
	shuffle     INTEGER NOT NULL
) STRICT;
