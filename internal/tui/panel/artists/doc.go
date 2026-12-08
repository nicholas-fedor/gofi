// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package artists is the Artists view: three columns side by side. They hold the artists of the
// active source, the albums of the artist under the artist cursor and the tracks of the album
// under the album cursor. They load page by page as the cursors move. Its keys and clicks move
// between the columns and play an album or an album from a track. They also add an artist's
// albums, an album or a track to the queue. It lists under the lineup's generation and reports
// how each request went to it. It loads what a key acts on through the load its caller gives.
// The outcome of that load sets the source's status. The caller draws the source picker's menu
// over it.
package artists
