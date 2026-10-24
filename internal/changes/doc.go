// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package changes passes the changes made outside the TUI to the TUI that shows them.
//
// The gofi commands over the socket, the scans of the music folders and their watch change what
// gofi keeps while the TUI runs. The keepers of what gofi keeps call a [Hub]'s methods after each
// change, and the hub hands a [Change] to the TUI attached to it.
package changes
