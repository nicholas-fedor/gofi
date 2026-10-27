// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package jellyfin talks to Jellyfin servers.
//
// Login trades the user's password for an access token, which is all gofi keeps. Requests carry
// the token in the Authorization header, never in the URL, and errors never carry it.
package jellyfin
