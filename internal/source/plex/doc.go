// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package plex is the Plex source driver. Its kind signs Plex servers in through plex.tv, and
// each server is a source to browse, search and play.
//
// Package tv signs in through plex.tv and reaches a server. Package pms talks to the server.
// Tokens travel in the X-Plex-Token header, never in URLs. They travel only over https or over
// plain http to a private network address. When the server refuses its token, the source asks
// plex.tv for the server's current one with the account token.
package plex
