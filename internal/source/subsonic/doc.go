// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package subsonic is the source driver for Subsonic-compatible servers such as Navidrome, Gonic,
// and Airsonic. Its kind signs in to a server and keeps only the salted token or the API key. Its
// server browses, searches, and plays the library through the client in
// [github.com/nicholas-fedor/gofi/internal/source/subsonic/api].
package subsonic
