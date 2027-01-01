# Accounts

## Kinds

- Each kind of source with an account is an `accounts.Kind`. `internal/drivers` holds the only table of them.
- Only `internal/app`, the tools, and the TUI's fakes build that table.
- A kind describes itself to the frontends through its `accounts.Declaration`. Keep a kind's names, sign-in methods, and add and edit rules there. A frontend must not repeat them.
- `Kind.PlanEdit` plans each edit.
- `Connect` builds one `source.Connection`, which holds the source's capabilities as fields.
- A sign-in method returns `signin.Flow` steps. The method names, field names, and failure categories the frontends show are in `internal/signin`.
- `accounts` and `source` import no driver.

## Manager

- `accounts/manager` makes every account write and keeps the `source.Registry` current.
- The CLI and the TUI add, edit, test, and remove sources through it.
- The TUI follows the registry through a `sourcelist.Follower`.

## Credentials

- Use the least powerful credential a service offers. That is a salted token or an API key for Subsonic, an access token for Jellyfin, and the account token from the PIN flow for Plex.
- Store one keyring item per credential field because an OS keyring limits the size of an item.
- Give every keyring call a timeout.

## Mirror

`accounts/mirror` copies each server's album and track listings into the database.

- Keep one copy per source. No listing mixes two sources.
- A source lists only from copies made at its account's current `Revision`. Raise the revision with every write that can change which library an account gives.
- `Kind.SameLibrary` decides whether an edit or a new sign-in gives the same library to the same user. If not, the write sets the account's `LibraryRevision` to the new revision. Never send a server a play or a favorite of a lower revision, and never show an item the play count of one.
- Search, covers, and playlists stay live. The server also answers any listing its copy cannot, such as the albums of a genre.
- `mirror.Keeper` updates one server at a time at startup, every 15 minutes, and after a refresh.
- Read the albums only when the server's `Marker` changed or is empty, or once a day. Write them only when one of them or their order changed. Copy the tracks only when an album changed.
- Everything the album copy keeps goes into its digest, including the order of the albums. A change the digest misses is never written.
- A source offers its server's own sort orders until its first copy is complete.
- The keeper then syncs favorites through `favorites.Library.SyncServer`. After the first sync, gofi's list is the correct one. Change a favorite on the server before you write it to the database.
