// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tabs holds the tabs of the main panel with their views and the tab that is open.
//
// It routes the keys, the messages, and the sizes to the views. It imports no view, since the TUI
// hands it each tab's view as a [view.View].
package tabs
