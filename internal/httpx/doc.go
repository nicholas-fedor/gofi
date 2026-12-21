// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpx holds what every remote source shares on the network.
//
// Its client bounds every wait, and its redaction keeps credentials in query strings out of logs. A
// redirect guard keeps credentials on the server they were meant for.
//
// A second client serves addresses that include their own credentials and follows redirects without
// passing the address on.
//
// A JSON reader bounds how many values a response may open. The network checks tell which addresses
// are on the user's own network, where plain http keeps credentials off networks the user does not
// control.
//
// Where an address comes from decides how it is checked:
//   - An address the user supplies, such as a station's stream or a podcast's feed, is fetched
//     under [WithOrigin]. The addresses it leads to reach the user's own network only when it is on
//     that network itself.
//   - An address a service's own answer names, such as a stream's playlist or a cover, is fetched
//     through a [Pinned] client. It reaches only the hosts that service serves its media from, such
//     as googlevideo.com for YouTube's audio or sndcdn.com for SoundCloud's.
//   - The service's API and a music server the user signed in to are fetched through a [Guard]
//     client, which keeps the credentials on the server they were meant for.
package httpx
