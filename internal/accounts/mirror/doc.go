// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mirror keeps a copy of each music server's album and track listings in the database,
// so a page of one costs the same as a page of the local files and scrolling never waits on the
// server.
//
// A [Store] holds the copies. A [Fill] writes a new copy of one of a source's listings while the
// listings still read the copy before it, and makes it the one they read once it is whole. A
// [Catalog] lists one source's copies in any order, a page at a time, and derives the source's
// artists from its albums. Each source's copy stays its own, so no listing mixes two sources.
package mirror
