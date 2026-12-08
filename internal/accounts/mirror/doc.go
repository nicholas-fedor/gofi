// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mirror keeps a copy of each music server's album and track listings in the database,
// so a page of one costs the same as a page of the local files and scrolling never waits on the
// server.
//
// A [Store] holds the copies. A [Fill] writes a new copy of one of a source's listings while the
// listings still read the copy before it, and makes it the one they read once it is whole. A
// [Catalog] lists one source's copies in any order, a page at a time, and derives the source's
// artists from its albums. Each source has a copy of its own, and a listing reads only the copy
// of its source.
//
// [Store.Sync] brings a server's copies up to date with as few requests as it can, and
// [Store.Resync] makes them again whatever the server says. A [Keeper] runs both while gofi runs:
// it follows the sources gofi lists, and [Keeper.Serve] puts the copies in front of a server's
// own listings, which still answer what the copies cannot. Once a copy is whole, the keeper tells
// the registry that the server's source lists in every order a copy does, as [Store.Sorting]
// gives them.
package mirror
