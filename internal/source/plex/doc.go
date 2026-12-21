// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package plex is the Plex source driver. Its kind signs Plex servers in through plex.tv, and each
// server is a source to browse, search, and play.
//
// [github.com/nicholas-fedor/gofi/internal/source/plex/tv] signs in through plex.tv and finds a
// server's best address, and [github.com/nicholas-fedor/gofi/internal/source/plex/pms] is the
// server's API client.
//
// Tokens are sent in the X-Plex-Token header and never in URLs. They are sent only over https or
// over plain http to a private network address. When the server refuses its token, the source asks
// plex.tv for the server's current one with the account token.
package plex
