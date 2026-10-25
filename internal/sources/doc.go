// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sources defines where music comes from. A [Source] opens a reference into a byte
// stream, and a [Registry] holds the sources by key, which playback opens queue items through.
//
// Media servers are browsed and searched live. Every listing and search asks the server, a page
// at a time, and nothing a server lists is stored in the database. Only local files are
// indexed. A queue entry from a server keeps the server's key, the track's ref and its display
// details, so it plays again after a restart without a lookup.
package sources
