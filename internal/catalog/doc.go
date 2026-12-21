// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package catalog holds the vocabulary every part of gofi shares about what it plays.
//
// A source lists artists, albums, tracks, and playlists in pages. A query selects them, and a sort
// orders the albums and playlists.
//
// A track has its format and ReplayGain data, and the queue remembers the list it came from.
//
// A play count says how often an item was played and when the last play was. A track's lyrics come
// line by line, synced when the source knows when each line is sung. This package parses the LRC
// text that files and servers store them as.
//
// The paging arithmetic that every source shares is here too. It checks a query and cuts a page out
// of a whole listing. It also sorts or samples albums a server sends whole, and sorts the playlists
// a source sends whole.
//
// A window is a listing that a frontend loads on demand, one page at a time.
//
// It imports nothing of gofi's own but the audio vocabulary of package audio, so every package can
// use it.
package catalog
