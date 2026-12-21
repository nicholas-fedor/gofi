// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package api is the client of the Jellyfin server API, with its wire types.
//
// Login trades the user's password for an access token, which is all gofi keeps. Requests send the
// token in the Authorization header, never in the URL, and errors never contain it.
package api
