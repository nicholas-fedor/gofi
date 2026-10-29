// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package local is the source of the user's own music folders. It lists and searches the index
// of the folders as a catalog. It reads the covers their files hold and plays the files from the
// local file system. Its scan package builds and refreshes the index, and its watch package
// keeps it current as the folders change.
package local
