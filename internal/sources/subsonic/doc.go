// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package subsonic talks to Subsonic-compatible servers such as Navidrome, Gonic and Airsonic.
//
// It never stores or sends the user's password. Login turns the password into the salted
// token the Subsonic API accepts, or uses an API key on servers that offer the OpenSubsonic
// apiKeyAuthentication extension. Errors never carry request URLs with their query strings.
package subsonic
