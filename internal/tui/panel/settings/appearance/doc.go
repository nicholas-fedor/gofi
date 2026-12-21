// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package appearance is the Appearance section of the Settings view.
//
// It lists the themes and previews the theme under the cursor at once. Below the list, the Auto,
// Dark, and Light choice previews another appearance. Enter keeps the pick, and esc puts back the
// kept one.
//
// Its buttons export the theme under the cursor and request the theme editor and the Import theme
// dialog from the caller. The caller passes it the themes imported, saved, and read elsewhere, and
// the terminal's appearance as it changes.
package appearance
