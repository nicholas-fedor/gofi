// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package themeeditor holds the theme editor, a dialog over the Settings view.
//
// It makes a new theme from a copy of another, or changes a theme the user saved. It edits the theme's
// name, its Dark or Light choice, and the color of each of the 20 tokens. A hex field and R, G, and B
// steppers set each color.
//
// The caller paints the whole screen in the editor's draft while the editor is open. The contrast policy
// is checked as the theme changes.
//
// Its save runs outside the update loop through the keeper the TUI hands it. A theme saved comes back as
// an [ask.ThemeSavedMsg]. The TUI takes it in whether the editor still shows or not.
package themeeditor
