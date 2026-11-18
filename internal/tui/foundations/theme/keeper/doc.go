// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package keeper keeps the user's theme files in the themes directory.
//
// The user's imported themes and the themes the theme editor saves are kept as gofi TOML, which
// [SaveDir] and [ReplaceDir] write and [LoadDir] reads. [LoadAll] lists the built-in themes with
// the kept ones. A [Keeper] does the same for the TUI, and also writes the themes it exports.
package keeper
