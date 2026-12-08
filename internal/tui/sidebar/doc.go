// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sidebar draws the full layout's Library sidebar and keeps its cursor.
//
// The sidebar lists the views, the sources with their status, and Settings. It draws the values
// passed to it and marks each row with its own zone tag, which the caller maps to what a click does.
// Its cursor moves with the list keys while the sidebar has focus.
package sidebar
