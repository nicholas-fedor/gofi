// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package pane draws the lines of a Settings section in the grammar of the section boards.
//
// A section builds its lines with [Rows], such as its title, rows with their hints, groups ended by
// a rule, list items, and directory paths.
//
// Each line shows a value at the right, such as pills, a stepper, buttons, a status, a text field,
// or a picker, and carries what the keys do on it.
//
// [Draw] draws the lines and marks their zones. A picker's open menu draws over the pane.
//
// The Settings view keeps the cursor, the open menu, the edited field, and the settings, which a
// section reads through its [Host].
package pane
