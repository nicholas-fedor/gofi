// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package gofi lists gofi's own playlists as a source, beside the sources that play their
// entries. It lists the playlists through [sources.PlaylistBrowser], owned by gofi, with each
// playlist's count and length from its entries, and lists a playlist's tracks under their own
// sources and refs, so the queue plays each entry through the source it came from. Entries that
// can no longer play, such as those of a removed server, are left out of the tracks, as the
// contract asks. The TUI reads every entry, with its [playlists.Availability], through
// [playlists.Library.Entries], by the ID [ParseRef] reads from a playlist's ref.
//
// [Lists] lists the same playlists after gofi's built-in lists, Favorites and Recently played,
// as the TUI's Playlists view shows them, each built-in list naming its rows' favorites or plays
// with whether each can still play.
//
// The source opens nothing itself: no queue item names it, since every entry plays under its
// own source.
package gofi
