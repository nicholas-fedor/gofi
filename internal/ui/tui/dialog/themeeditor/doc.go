// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package themeeditor holds the theme editor, a dialog over the Settings view that makes a new
// theme from a copy of another, or changes a theme the user saved: its name, Dark or Light, and
// the color of each of the 20 tokens, through a hex field and R, G and B steppers. The caller
// paints the whole screen in [Dialog.Draft] while the editor is open, and the contrast policy is
// checked as the theme changes. Its save runs outside the update loop through the keeper the TUI
// hands it, and a theme saved comes back as a [SavedMsg], which the TUI takes in whether the
// editor still shows or not.
package themeeditor
