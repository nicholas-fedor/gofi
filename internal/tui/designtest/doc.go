// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package designtest holds what the TUI's tests share to compare what they draw with the design
// boards. It holds these:
//   - The board frames exported under internal/tui/testdata/design, the regions of them a test
//     draws alone, and the palette of the theme the boards use.
//   - The playback states the boards show, with the Queue board's queue and the Now playing
//     board's output and scrobble report.
//   - A mock argument matcher for a volume the TUI sets, which allows a floating-point rounding.
//   - The boards' dialogs: where they show, the clock their countdowns count with, and how a
//     dialog's calls, keys and outcomes run in a test.
//   - The frame readers, which read a drawn dialog as a user sees it. They find a control by the
//     text it shows and the control in focus. They read the status line, the title, the rows, the
//     box and the warning under a field, and they check the rows a dialog names as blank.
//   - The favorites the marks of a board's current item ask.
//
// The fakes of each screen's boards live in its subpackages: accounts, library, playlists, radio
// and settings.
package designtest
