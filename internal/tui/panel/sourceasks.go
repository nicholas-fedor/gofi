// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

// LibrarySettingsMsg asks the TUI to open the Settings view on its Library section, where the
// music folders live, as the local files' Edit button does.
type LibrarySettingsMsg struct{}

// RefreshMsg asks the TUI to refresh the active source and list it again, as ctrl+r does, such as
// after the source was signed in to again.
type RefreshMsg struct{}
