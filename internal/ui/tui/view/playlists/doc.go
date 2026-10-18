// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playlists is the Playlists view: the playlists of the source it lists, which it chooses
// apart from the active source, as a table or a grid of cover cards that loads page by page, and
// the playlist detail that opens from it, which shows a playlist as the album detail shows an
// album. gofi's own lists come first among its sources: Favorites and Recently played, whose rows
// play, open or unmark what they are, and the user's playlists, whose keys rename, delete and
// reorder them. Its requests run under a generation of its own, so switching the active source
// never cancels them, and it reports how each went to the source set. It asks the caller, by
// message, for the dialogs that name, rename and delete a playlist, and for what a row of
// Favorites or Recently played opens. The Add to playlist menu, [AddTo], adds a track or an album
// to one of gofi's own playlists from any view.
package playlists
