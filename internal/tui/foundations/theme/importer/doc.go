// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package importer reads theme files in the formats gofi imports.
//
// [ReadImport] reads a theme file in gofi TOML, Ghostty, or base16 or base24. It gives the theme an
// ID and a name that are free, and makes the copy that meets the contrast policy. [ReadTheme] also
// reads a path in the user's home directory.
package importer
