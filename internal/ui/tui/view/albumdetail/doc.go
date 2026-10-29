// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package albumdetail is the album detail: one album's cover, title, artist and meta row above
// its tracks. The tracks load from the album's source under the lineup's generation. Its keys
// and clicks play the album from a track and add a track or the whole album to the queue. They
// also move the cursor, and esc or the back hint asks the caller to close it. The track list and
// the panel it draws in, [detail.List] and [detail.DrawPage], also serve the playlist detail,
// which shows a playlist as an album.
package albumdetail
