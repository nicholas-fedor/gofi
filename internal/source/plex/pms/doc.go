// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package pms has the API client of a Plex Media Server and the values the server sends.
//
// Every request introduces gofi by its client identifier. Tokens are sent in the X-Plex-Token
// header, never in URLs. They are sent only over https or over plain http to a private network
// address, which means a token never crosses the internet unencrypted.
package pms
