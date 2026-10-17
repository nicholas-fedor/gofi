// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package themeimport holds the Import theme dialog, which shows over the Settings view: the
// theme file to import, read a pause after its path changes, its details and colors, and whether
// it reads well. Its reads and keeps run outside the update loop through the keeper the TUI
// hands it, and a theme kept comes back as a [KeptMsg], which the TUI takes in whether the
// dialog still shows or not.
package themeimport
