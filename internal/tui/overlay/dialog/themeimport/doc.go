// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package themeimport holds the Import theme dialog.
//
// It shows over the Settings view. It asks for the theme file to import and reads it a pause after its path
// changes. Then it shows the file's details and colors and whether it reads well.
//
// Its reads and keeps run outside the update loop through the keeper the TUI hands it. A theme kept comes
// back as an [ask.ThemeKeptMsg]. The TUI takes it in whether the dialog still shows or not.
package themeimport
