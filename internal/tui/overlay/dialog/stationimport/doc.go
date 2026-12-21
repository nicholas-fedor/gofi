// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package stationimport holds the Import M3U/PLS dialog.
//
// "i" opens it in the Radio view. It asks for the playlist's path and then lists the stations in
// the playlist, each with a check box. The stations the Radio view lists already are marked and
// left unchecked.
//
// Its read and import run outside the update loop through the importer the TUI hands it. The
// stations imported come back as a message of their own. The TUI takes it in whether the dialog
// still shows or not.
package stationimport
