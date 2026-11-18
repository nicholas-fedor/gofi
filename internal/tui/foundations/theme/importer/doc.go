// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package importer reads theme files in the formats gofi imports.
//
// [Import] reads a theme in gofi TOML, Ghostty or base16 or base24. It names the theme apart
// from the themes there are and makes the copy that meets the contrast policy. [ReadImport]
// reads the file first, and [ReadTheme] also reads a path in the user's home directory.
// [ParseGhostty] and [ParseBase16] read the formats on their own.
package importer
