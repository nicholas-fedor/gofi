// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sourcelist holds a frontend's copy of the sources the source registry lists, and what the
// frontend learns of them on its own:
//   - each source's status from the calls made for it.
//   - the counts its listings told.
//   - whether a search of every source includes the music folders.
//
// It also says how a source menu and the sidebar list each source.
package sourcelist
