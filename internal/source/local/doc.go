// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package local is the source of the user's own music folders.
//
// It plays the files from the local file system, and it holds the tracks the index keeps of them.
// Its index package lists and searches the index as a catalog, and its tags package reads the
// files' tags. Its scan package builds and refreshes the index, and its watch package updates it as
// the folders change.
package local
