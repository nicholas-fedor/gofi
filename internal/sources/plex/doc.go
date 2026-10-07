// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package plex talks to plex.tv and Plex Media Server.
//
// gofi signs in with Plex's PIN flow: the user approves a link on plex.tv and gofi receives an
// account token for its own device entry, which the user can revoke under Authorized Devices.
// Servers know these tokens locally, so they authenticate gofi's requests without asking
// plex.tv each time. Tokens travel in the X-Plex-Token header, never in URLs.
package plex
