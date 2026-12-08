// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tracks is the Tracks view: the tracks of the active source as a table that loads page
// by page as the cursor moves, or its favorite tracks alone while Favorites only is chosen. Its
// keys and clicks play from a track and add a track or its album to the queue. They also move
// the cursor. Its source and sort pickers are in the panel's top border. A choice in the source
// menu requests another active source from the TUI, and the sort menu chooses Favorites only. It
// lists under the lineup's generation and reports how each page went to it. It loads an album
// through the runtime's load. The outcome of that load sets the source's status.
package tracks
