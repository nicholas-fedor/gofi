-- The settings of the local files take the local prefix: local.paths, local.watch and
-- local.poll_minutes, which keep the values the user set under the library prefix.
UPDATE settings SET key = 'local.paths' WHERE key = 'library.paths';
UPDATE settings SET key = 'local.watch' WHERE key = 'library.watch';
UPDATE settings SET key = 'local.poll_minutes' WHERE key = 'library.poll_minutes';
