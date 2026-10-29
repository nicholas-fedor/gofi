// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package directory finds internet radio stations in radio-browser.info, the community station
// directory. It follows the directory's client rules:
//   - it finds the directory's servers through DNS rather than naming one.
//   - it tries them in random order and moves to the next when one fails.
//   - it sends a User-Agent that names gofi and its version.
//   - it tells the directory when the user starts a station, so popular stations rank higher for
//     everyone.
//
// It keeps the tag, country and language lists in memory once fetched. It stops when a server
// asks it to slow down. Its finder remembers the stations of the last search in a file, so the
// short IDs a search shows name a station later.
package directory
