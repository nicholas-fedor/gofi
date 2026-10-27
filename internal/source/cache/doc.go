// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package cache keeps a live source's recent listings in memory. A [Browser] sits in front of
// a source's [source.Browser] and answers repeated requests itself, so paging back over albums
// already seen, or switching back to a source, does not ask its server again. [Wrap] puts one
// cache in front of a connection's browser and each of its listings, its artists, its tracks and
// its playlists. [Browser.Refresh] drops everything it holds, for a reload the user asks for.
package cache
