// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package keymap names the keys more than one part of the TUI binds, as bubbletea's
// KeyPressMsg.String names them. Every view, overlay and dialog then binds a key by one name.
//
// It also holds the groups of keys the help overlay lists. A view declares the group of its own
// keys with them and leaves the drawing to the overlay.
package keymap
