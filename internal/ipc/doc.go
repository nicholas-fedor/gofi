// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ipc lets gofi commands control the running instance over a local socket.
//
// Messages are newline-delimited JSON shaped like JSON-RPC 2.0. A connection opens with a hello
// request that names the protocol version, and the server closes connections that skip it or
// speak another version. The methods mirror the playback controller, and paths sent by the
// client are turned into queue items by the server, which owns the library. The config methods
// read and change the instance's settings, which it writes itself, so a change applies at once.
// Settings never hold credentials, so none cross the socket.
package ipc
