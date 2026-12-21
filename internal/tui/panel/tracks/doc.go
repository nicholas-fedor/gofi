// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tracks is the Tracks view. It lists the tracks of the active source as a table that loads
// page by page as the cursor moves. While the favorites toggle is on, it lists the favorite tracks
// alone.
//
// Its keys and clicks move the cursor, play from a track, and add a track or its album to the
// queue.
//
// Its source and sort pickers are in the panel's top border. A choice in the source menu requests
// another active source from the TUI, and the sort menu chooses an order.
//
// It lists under the lineup's generation and reports how each page went to it. It loads an album
// through the runtime's load. The outcome of that load sets the source's status.
package tracks
