// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package albums is the Albums view. It lists the albums of the active source as a table or as
// a grid of cover cards, which loads page by page as the cursor moves. The albums come in the
// order its sort menu chose. While Favorites only is chosen, it lists the favorite albums alone.
// While its artist filter is set, it lists one artist's albums. Its keys and clicks move the
// cursor and add an album to the queue. They also change the order from a column title, and open
// the album detail in place of the list: one album's cover, title, artist and meta row above its
// tracks, which play from a track or join the queue. Its source and sort pickers sit in the
// panel's top border. It lists under the lineup's generation and reports how each page went to
// it.
package albums
