// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package plex talks to plex.tv and Plex Media Server.
//
// gofi signs in with Plex's device-key flow: each gofi holds an Ed25519 key, registers it with
// a PIN the user approves on plex.tv, and from then on proves itself by signing short JWTs.
// The account token plex.tv hands out lasts seven days and is refreshed with the key, so no
// long-lived account token is kept. Tokens travel in the X-Plex-Token header, never in URLs.
package plex
