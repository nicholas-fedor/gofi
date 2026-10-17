// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package designtest holds what the TUI's tests share to compare what they draw with the design
// boards: the board frames exported under internal/ui/tui/testdata/design, the regions of them a
// test draws alone, the palette of the theme the boards use, the playback states the boards
// show, and the boards' dialogs: where they show, the clock their countdowns count with, how a
// dialog's calls, keys and outcomes run in a test, the fakes of the adders, linkers and editors
// the dialogs of the sources, the scrobbling services, the themes and the stations call, and the
// Sources view's admin, accounts and servers, which answer as the boards' servers, accounts,
// files and library do.
package designtest
