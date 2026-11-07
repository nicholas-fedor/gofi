// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package accounts holds the fakes the TUI's tests run the dialogs of the sources with. Its
// Accounts manager hands each call to one fake per kind of account-backed source: Subsonic,
// Jellyfin, Plex, SoundCloud and YouTube. Each records what its kind's dialogs ask of it. It also
// holds the Sources view's admin, accounts and servers, which answer as the boards' servers,
// accounts, files and library do, and what the YouTube boards find on the computer.
package accounts
