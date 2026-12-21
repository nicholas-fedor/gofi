// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package source defines where music comes from. A [Source] opens a reference into a byte stream,
// and a [Registry] holds the sources by key, which playback opens queue items through.
//
// Only local files are indexed.
//
// Media servers are searched live, and gofi keeps a copy of each server's album and track listings.
// A [Connection] names its server for that copy through Mirror. Everything else a server lists,
// such as its playlists, is asked of the server a page at a time.
//
// A queue entry from a server keeps the server's key, the track's ref, and its display details.
// That lets it play again after a restart without a lookup.
package source
