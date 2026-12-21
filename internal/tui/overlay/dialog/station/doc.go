// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package station has the dialogs of an internet radio station, which are Add station, Edit
// station, and the dialog that asks before a station is removed.
//
// The account dialog runs the first two. Their calls run outside the update loop through the adder,
// the editor, and the remover the TUI hands them. The station added, saved, or removed comes back
// as a message of its own, which the TUI takes in whether the dialog still shows or not. Edit
// station's Remove asks for the remove dialog.
package station
