// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package attach hands a terminal over the socket to gofi serve, which runs the TUI on it.
//
// The attaching gofi asks over its connection, passes the terminal's input and output descriptors
// once gofi serve accepts, and then sends the terminal's sizes as it resizes. Only the descriptors
// and the variables that tell what the terminal draws cross the socket. Unix systems pass
// descriptors over a socket, so only they attach.
package attach
