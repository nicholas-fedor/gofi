// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package designtest holds what the TUI's tests share to compare what they draw with the design
// boards: the board frames exported under internal/ui/tui/testdata/design, the regions of them a
// test draws alone, the palette of the theme the boards use, the playback states the boards
// show, the albums the Albums boards list with the browser that serves them and the album the
// album detail board shows, and the boards' dialogs: where they show, the clock their countdowns count with, how a
// dialog's calls, keys and outcomes run in a test, the fakes of the adders, linkers and editors
// the dialogs of the sources, the scrobbling services, the themes and the stations call, the
// Sources view's admin, accounts and servers, which answer as the boards' servers, accounts,
// files and library do, and what the Settings view and the theme editor show on their boards:
// the settings, the scrobble links, the directories, the output and the desktop check, the
// themes the theme list shows and where its panel lies, the fakes of the settings store and the
// theme files, and the theme the user saved. The Playlists boards get the playlists of YouTube,
// Navidrome and gofi's own lists, Liked Music's videos, Late Night's entries, the favorites and
// plays of Favorites and Recently played, the fakes of a source's playlists and of gofi's own
// library, and the favorites the marks of a board's current item ask.
package designtest
