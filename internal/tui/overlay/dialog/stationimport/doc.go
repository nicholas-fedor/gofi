// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package stationimport holds the Import M3U/PLS dialog, which the Radio view's i opens. It asks
// for the playlist's path, then lists the stations the playlist holds, each with a check box. The
// stations the Radio view lists already are marked and left unchecked. Its read and import run
// outside the update loop through the importer the TUI hands it. The stations imported come back
// as a message of their own, which the TUI takes in whether the dialog still shows or not.
package stationimport
