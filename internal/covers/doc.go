// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package covers keeps album covers in a disk cache. A [Cache] fetches each cover once from its
// source's [sources.ArtFetcher], scales it down, keeps it as a PNG file under the art
// directory, and remembers for a while the albums that have none. Covers live on disk only,
// never in the database.
package covers
