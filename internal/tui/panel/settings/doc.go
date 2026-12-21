// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package settings is the Settings view, which shows in place of the open tab.
//
// The section list is at the left, and the section under its cursor is at the right. Each section
// is a package beneath this one that draws its lines through components/pane and reaches the view
// through [pane.Host].
//
// The view keeps the section list, the cursor of each section, the open picker menu, the field
// being edited, and the settings the sections show. It changes a setting at once and writes it to
// the store, one write at a time per setting.
//
// By message, the sections request from the caller what they cannot do themselves, such as the
// Sources view or a rescan of the music folders.
//
// The view's reads and writes run outside the update loop and hand their outcome back as messages
// for Update.
package settings
