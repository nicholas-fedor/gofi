// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package listing helps library servers list their albums, artists, tracks and playlists one
// page at a time: it checks a page's bounds, cuts a page from a whole list, converts a server's
// items and leaves out the tracks it cannot play, and sorts or samples albums in the orders a
// server cannot list them in itself.
package listing
