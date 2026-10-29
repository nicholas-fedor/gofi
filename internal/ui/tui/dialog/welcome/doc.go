// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package welcome holds the Welcome dialog of the first run. It shows over an empty Library panel
// when gofi has no music folders and no servers. It asks for the music folders and shows how many
// audio files they hold. It offers the servers to add. It picks the theme and previews it as it
// is picked. Its count of the folders runs outside the update loop through the function the TUI
// hands it. What it keeps goes through the TUI's own commands: the folders and their scan, the
// theme and the dismissal of the first run. Its server buttons ask the TUI for their dialogs.
package welcome
