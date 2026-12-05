// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package catalog holds the vocabulary every part of gofi shares about what it plays.
//
// A source lists artists, albums, tracks and playlists in pages, which a query selects and an album
// or a playlist sort orders. A track carries its format and ReplayGain data, and the queue
// remembers the list it came from. A play count says how often an item was played and when the
// last play was. A track's lyrics come line by line, synced when the source knows when each line
// is sung, and the LRC text that files and servers hold them in parses here. The paging
// arithmetic that every source shares lives here too.
// It checks a query and cuts a page out of a whole listing. It also sorts or samples albums a
// server sends whole, and sorts the playlists a source sends whole. A window holds a listing that a
// frontend loads lazily, one page at a time.
//
// It imports nothing of gofi's own but the audio vocabulary of package audio, so every package
// can use it.
package catalog
