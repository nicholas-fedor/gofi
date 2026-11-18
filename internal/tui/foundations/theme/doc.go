// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package theme maps gofi's semantic color tokens to colors. The TUI draws only with tokens, so
// a theme changes every color at once.
//
// A token's color is a fixed RGB color, one of the terminal's 16 ANSI colors, or the terminal's
// default foreground or background. Built-in themes are generated from the locked design tokens
// in design/tokens.json and use fixed colors. The Terminal (ANSI) theme is defined in code
// and uses only the terminal's own colors, so gofi takes on the terminal's color scheme.
//
// # Contrast
//
// [Policy] is the design's contrast policy, the least ratio of each pair of tokens drawn one on
// the other. [Unmet] lists the pairs a theme falls short on. [Adjust] moves each color that
// falls short the least it must toward white or black, as the built-in themes' adjustments did.
//
// # Picks
//
// A [Pick] is a value of the ui.theme and ui.appearance settings. A [Resolver] finds the theme a
// pick paints with, given the terminal's appearance. It falls back on [FallbackFamily]. It also
// finds the pick that paints with a theme. [FamilyOf] names a built-in theme's family, and
// [With] puts a theme in place of the one of its ID.
//
// # Theme files
//
// A theme file is gofi TOML, which [Parse] reads and [Theme.Encode] writes, named by the theme's
// ID with [FileExt]. [ReadCapped] reads one no larger than gofi reads. The TUI's theme editor
// names a new theme by [Slug] apart from the themes [Taken] checks, and never writes over a theme
// [IsBuiltin] reports.
package theme
