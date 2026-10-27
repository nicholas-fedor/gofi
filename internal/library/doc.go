// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package library lists gofi's own lists as a source's playlists, for the Playlists view. [Lists]
// lists Favorites and Recently played first, while gofi keeps them, and the user's playlists after
// them. Each list names its rows' favorites, plays or entries with whether each can still play.
// A list's tracks play under their own sources and refs, so the queue plays each through the
// source it came from, and tracks that can no longer play, such as those of a removed server, are
// left out of them. The TUI reads a playlist's entries through [playlists.Library.Entries], by the
// ID [ParseRef] reads from the playlist's ref.
package library
