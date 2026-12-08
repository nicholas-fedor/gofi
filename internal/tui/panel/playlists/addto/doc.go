// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package addto is the Add to playlist menu, which adds a track or an album to a playlist from any
// view: one of gofi's own, or one of the server the row comes from.
//
// The menu hangs under the row under the cursor of the view that shows. It lists gofi's own
// playlists, then the row's server's playlists that the user can change, then the rows that create
// one, and reports each add with a toast.
package addto
