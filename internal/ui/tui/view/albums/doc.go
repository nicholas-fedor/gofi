// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package albums is the Albums view: the albums of the active source as a table, or as a grid of
// cover cards, that loads page by page as the cursor moves, in the order its sort menu chose, or
// the favorite albums alone while Favorites only is chosen, or one artist's albums while its
// artist filter is set. Its keys and clicks move the cursor, add an album to the queue, change the
// order from a column title, and ask the caller to open the album detail. It lists under the
// source set's generation and reports how each page went to it. The caller draws the source and
// sort menus over it. The cover grid, the rows of a listing and the panel's borders, [Grid],
// [Rows] and [Panel], also serve the Playlists view, which lists its playlists as albums.
package albums
