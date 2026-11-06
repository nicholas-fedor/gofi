// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package changes passes the changes made outside the TUI to each TUI that shows them.
//
// The gofi commands over the socket, the scans of the music folders and their watch change what
// gofi keeps while the TUI runs, and the scrobbler reports how scrobbling stands. What makes each
// change publishes a [Change] on a [Bus], and each TUI follows the bus through its own
// subscription.
package changes
