// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package api is the client of the Subsonic API that servers such as Navidrome, Gonic, and Airsonic
// speak, with its wire types.
//
// It never stores or sends the user's password. Login turns the password into the salted token the
// Subsonic API accepts, or uses an API key on servers that offer the OpenSubsonic
// apiKeyAuthentication extension. Errors never include request URLs with their query strings.
package api
