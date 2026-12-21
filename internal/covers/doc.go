// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package covers keeps album covers in a disk cache.
//
// A [Cache] fetches each cover once from its source's [source.ArtFetcher], scales it down, and
// stores the whole cover and a copy at each smaller size a caller draws it at. It also remembers
// for a while the albums that have none. Covers live on disk only and never in the database.
package covers
