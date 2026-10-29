// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ipc lets gofi commands control the running instance over a local socket.
//
// Messages are newline-delimited JSON shaped like JSON-RPC 2.0. A connection opens with a hello
// request that names the protocol version. The server closes connections that skip it or speak
// another version. The methods mirror the playback controller. The server turns the paths the
// client sends into queue items, since it owns the library. The config methods read and change
// the instance's settings. The instance writes them itself, so a change applies at once.
// Settings never hold credentials, so none cross the socket.
package ipc
