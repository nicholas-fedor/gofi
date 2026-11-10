// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tv talks to plex.tv: linking gofi with a code, the account's servers, and choosing and
// reaching one of them.
//
// gofi signs in with Plex's PIN flow. The user approves a link on plex.tv, and gofi receives an
// account token for its own device entry. The user can revoke it under Authorized Devices.
// Servers know these tokens locally, so they authenticate gofi's requests without asking
// plex.tv each time. Of a server's connections, gofi tries https first, plex.direct addresses
// included. The relay comes last among them. Then gofi tries plain http on a private network
// when the server allows insecure connections. It never sends a token over http to a public
// address.
package tv
