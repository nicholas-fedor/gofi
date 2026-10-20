// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpx holds what every remote source shares: an HTTP client with bounded waits,
// error redaction that keeps credentials in query strings out of logs, a redirect guard that
// keeps credentials on the server they were meant for, a client for addresses that carry their
// own credentials, which follows redirects without passing the address on, a read-ahead buffer
// that keeps network reads off the audio thread, a reader that bounds how many values a JSON
// response may open, and the checks of which addresses are on the user's own network, where
// plain http keeps credentials off networks the user does not control.
package httpx
