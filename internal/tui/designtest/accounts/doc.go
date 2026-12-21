// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package accounts holds the fakes the TUI's tests run the dialogs of the sources with.
//
// Its Accounts manager hands each call to the fake of its kind of source. The kinds are Subsonic,
// Jellyfin, Plex, SoundCloud, and YouTube. Each fake records what its kind's dialogs ask of it.
//
// It also has the Sources view's admin, accounts, and servers and what the YouTube boards find on
// the computer. The first three answer as the boards' servers, accounts, files, and library do.
package accounts
