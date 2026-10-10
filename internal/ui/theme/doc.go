// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package theme maps gofi's semantic color tokens to colors. The TUI draws only with tokens, so
// a theme changes every color at once.
//
// A token's color is a fixed RGB color, one of the terminal's 16 ANSI colors, or the terminal's
// default foreground or background. Built-in themes are generated from the locked design tokens
// in docs/design/tokens.json and use fixed colors. The Terminal (ANSI) theme is defined in code
// and uses only the terminal's own colors, so gofi takes on the terminal's color scheme.
package theme
