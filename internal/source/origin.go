// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

// Origin names the library a source gives. A source keeps its key when it is edited to another server or
// account, and its revision tells the two apart. What gofi keeps from a source, such as its covers and the
// copies of its listings, is kept by its origin.
type Origin struct {
	// Key is the key of the source, such as local or subsonic:3.
	Key string
	// Revision is the source's revision, as [Connection] gives it.
	Revision int64
}
