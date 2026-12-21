// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package library lists gofi's own lists as a source's playlists, for the Playlists view.
//
// [Lists] lists Favorites and Recently played first, while gofi keeps them, and then the user's
// playlists. Each list gives the favorites, plays, or entries of its rows with whether each can
// still play.
//
// A list's tracks play under their own sources and refs. The queue plays each through the source it
// came from. Tracks that cannot play anymore, such as those of a removed server, are left out.
//
// The TUI reads a playlist's entries through [playlists.Library.Entries], by the ID [ParseRef]
// reads from the playlist's ref. [OpenList] says what each row of a playlist a detail shows queues.
//
// The package also lists the favorites the views show first. [FavoriteAlbums] lists a source's
// favorite albums, and [FavoriteStations] tells which stations are favorites.
package library
