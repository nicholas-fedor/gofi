-- The list each queue entry was queued from, such as a server's playlist or one of gofi's own. The
-- columns hold the key of its source and its ref there, so the list's views mark the entry that
-- plays after a restart too. Both are '' for an entry queued from anything else, as for the entries
-- queued before this migration. A ref is never an address.
ALTER TABLE queue ADD COLUMN from_source TEXT NOT NULL DEFAULT '';
ALTER TABLE queue ADD COLUMN from_ref TEXT NOT NULL DEFAULT '';
