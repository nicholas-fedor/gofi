// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package format writes the numbers, counts, times, and text the command line and the TUI show, so
// both write them the same way.
//
// It also makes text from a tag, a station, or a server safe to show and store, so no part of gofi
// hands a terminal or a desktop an escape sequence.
package format
