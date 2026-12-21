// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package remote is playback over the socket. It has the playback and queue methods the running
// gofi serves through internal/ipc, the state it streams to the clients that subscribe, and
// [Remote].
//
// It calls them for the commands. Its wire types carry display metadata only and never the
// reference a source opens, so nothing that could hold credentials crosses the socket.
package remote
