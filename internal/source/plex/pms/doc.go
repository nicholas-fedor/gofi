// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package pms talks to a Plex Media Server: its API client and the values it sends.
//
// Every request introduces gofi by its client identifier. Tokens travel in the X-Plex-Token
// header, never in URLs. They travel only over https or over plain http to a private network
// address, so a token never crosses the internet unencrypted.
package pms
