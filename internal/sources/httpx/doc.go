// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpx holds what every remote source shares: an HTTP client with bounded waits,
// error redaction that keeps credentials in query strings out of logs, and a read-ahead buffer
// that keeps network reads off the audio thread.
package httpx
