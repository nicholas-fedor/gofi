// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package media holds the vocabulary every part of gofi shares about what it plays. A source
// lists artists, albums, tracks and playlists in pages, which a query selects and an album sort
// orders. A track carries its format and ReplayGain data, and the queue remembers the list it
// came from. The paging arithmetic that every source shares lives here too. It checks a query
// and windows a whole listing. It also sorts or samples albums a server sends whole. The audio
// engine and the stream readers share its frame arithmetic, which turns frames at a rate into a
// time and back without wrapping, and turns seconds with a fraction into a time the same way on
// every platform.
//
// It imports nothing of gofi's own, so every package can use it.
package media
