// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package dialog holds what every dialog of the TUI shares:
//   - the interface the TUI drives an open dialog through and the layouts a dialog shows in.
//   - the outcomes of a dialog's calls and how the dialog claims its own.
//   - the zones of a dialog's box and of its controls.
//   - the box with the title in its top border.
//   - the fitting that drops a dialog's blank rows in a short area.
//   - the confirm box that asks before an action is taken.
package dialog
