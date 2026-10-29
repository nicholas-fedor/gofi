// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package albums is the Albums view. It lists the albums of the active source as a table or as
// a grid of cover cards, which loads page by page as the cursor moves. The albums come in the
// order its sort menu chose. While Favorites only is chosen, it lists the favorite albums alone.
// While its artist filter is set, it lists one artist's albums. Its keys and clicks move the
// cursor and add an album to the queue. They also change the order from a column title and ask
// the caller to open the album detail. It lists under the lineup's generation and reports how
// each page went to it. The caller draws the source and sort menus over it. The cover grid, the
// rows of a listing and the panel's borders ([Grid], [Rows] and [Panel]) also serve the
// Playlists view, which lists its playlists as albums.
package albums
