// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package changes passes the changes made outside the TUI to the TUIs that show them.
//
// The gofi commands over the socket, the scans of the music folders, and their watch change what
// gofi keeps while the TUI runs, and the scrobbler reports how scrobbling stands. What makes each
// change publishes a [Change] on a [Bus], and each TUI follows the bus through its own
// subscription. A notification for the terminal goes through [Notices] instead, which keeps
// nothing for a TUI that no terminal shows.
package changes
