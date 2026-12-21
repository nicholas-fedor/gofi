// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ipc is the local socket that gofi commands use to call the running gofi.
//
// Messages are newline-delimited JSON shaped like JSON-RPC 2.0. A connection opens with a hello
// request that gives the protocol version. The server closes connections that skip it or speak
// another version.
//
// The package transports the messages and declares no methods of its own. Each part of gofi
// declares its methods as [Method] values, registers them on the [Server], and calls them through
// the [Client].
//
// A message the server cannot parse is answered with ID 0, since its own ID cannot be read.
// JSON-RPC 2.0 answers it with null, and gofi's own client is the only one that speaks this
// protocol.
package ipc
