-- When the server last finished scanning its library, as of the last sync. A sync whose server
-- reports the same time has nothing new to copy.
ALTER TABLE sources ADD COLUMN synced_scan TEXT NOT NULL DEFAULT '';
