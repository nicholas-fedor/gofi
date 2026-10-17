// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package remote connects the media servers the user added, such as Navidrome, Jellyfin and
// Plex, to browsing, search and playback. It builds each server from its stored credentials
// without contacting it, and registers its playback source under the server's [accounts.Account.Key].
//
// Servers are browsed and searched live. Every listing and search asks the server, a page at a
// time, and nothing a server lists is stored in the database. Only local files are indexed. A
// queue entry from a server keeps the server's key, the track's ref and its display details, so
// it plays again after a restart without a lookup.
package remote
