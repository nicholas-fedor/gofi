// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tracks is the Tracks view: the tracks of the active source as a table that loads page
// by page as the cursor moves, or its favorite tracks alone while Favorites only is chosen. Its
// keys and clicks play from a track, add a track or its album to the queue, and move the cursor.
// It lists under the source set's generation and reports how each page went to it, and it loads
// an album through the load its caller gives, so the outcome sets the source's status. The
// caller draws the source and sort menus over it.
package tracks
