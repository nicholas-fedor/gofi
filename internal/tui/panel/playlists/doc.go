// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playlists is the Playlists view, which lists the playlists of a source it chooses apart
// from the active source.
//
// It lists them as a table or a grid of cover cards that loads page by page. The playlist detail
// opens from it and shows a playlist as the album detail shows an album.
//
// gofi's own lists come first among its sources. The rows of Favorites and Recently played play,
// open, or unmark what they are. The keys of the user's playlists rename, delete, and reorder them.
//
// The view's requests run under a generation of its own, so switching the active source never
// cancels them.
//
// Its source picker and source menu offer the sources that keep playlists. Its sort picker and sort
// menu offer the orders the listed source lists its playlists in.
//
// It reports how each request went to the lineup. It asks the caller, by message, for the dialogs
// that name, rename, and delete a playlist, and for what a row of Favorites or Recently played
// opens.
package playlists
