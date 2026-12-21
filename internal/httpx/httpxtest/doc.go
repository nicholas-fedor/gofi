// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpxtest provides HTTP servers and a transport for the tests of remote clients.
//
// The servers check what the clients of remote sources send when a server redirects them. One
// records every request it gets, and the others redirect every request to it. The transport serves
// a client's requests with a handler in memory.
package httpxtest
