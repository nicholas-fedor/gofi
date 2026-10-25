// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpx holds what every remote source shares on the network. Its client bounds every
// wait, and its redaction keeps credentials in query strings out of logs. A redirect guard keeps
// credentials on the server they were meant for. A second client serves addresses that carry
// their own credentials and follows redirects without passing the address on. A JSON reader
// bounds how many values a response may open. The network checks tell which addresses are on
// the user's own network, where plain http keeps credentials off networks the user does not
// control.
package httpx
