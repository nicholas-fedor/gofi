// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playlist holds the playlist command, which lists and shows gofi's own playlists from
// the database, and creates, renames, deletes, edits and plays them. While gofi runs, the changes
// and playlist play go through it over its socket, so the running gofi makes each change as the
// one writer of its database. Otherwise the command opens a session of its own under the instance
// lock, and an add takes the items from the saved queue.
package playlist
