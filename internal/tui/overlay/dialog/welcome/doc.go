// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package welcome holds the Welcome dialog of the first run. It shows over an empty Library panel
// when gofi has no music folders and no servers.
//
// It asks for the music folders, shows how many audio files they hold, and offers the servers to
// add. It picks the theme and previews it as it is picked.
//
// It counts, keeps, and scans the folders through the setup the TUI hands it, and records in the
// settings that the first run was dismissed. The theme it picks is kept through the TUI's command.
//
// Its server buttons send the TUI an ask to open their dialogs over it.
package welcome
