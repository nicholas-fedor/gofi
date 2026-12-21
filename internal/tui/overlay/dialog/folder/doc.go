// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package folder holds the Add folder dialog of the Settings view's Library section.
//
// It takes a path to add to the music folders, and a folder must exist at that path. Its check runs
// outside the update loop through the function the TUI hands it. A folder that is there goes to the
// music folders through the TUI's own write.
package folder
