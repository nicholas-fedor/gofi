// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpxtest provides HTTP servers and transports for the tests of remote clients.
//
// The servers check what the clients of remote sources send when a server redirects them. One
// records every request it gets, and the others redirect every request to it. The transports serve
// a client's requests in memory, one with a handler and one with a function.
package httpxtest
