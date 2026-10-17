// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package welcome holds the Welcome dialog of the first run, which shows over an empty Library
// panel when gofi has no music folders and no servers: the music folders and how many audio files
// they hold, the servers to add, and the theme, which it previews as it is picked. Its count of
// the folders runs outside the update loop through the function the TUI hands it. What it keeps,
// the folders and their scan, the theme and the dismissal of the first run, goes through the
// TUI's own commands, and its server buttons ask the TUI for their dialogs.
package welcome
