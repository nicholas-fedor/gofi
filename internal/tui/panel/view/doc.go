// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package view is the contract between the TUI and the views of its main panel. It has the View
// each view implements, the Runtime and Frame the TUI hands it, the rows its shared keys act on,
// and the messages a view and the TUI send each other.
//
// Each view is a package of its own beside it.
package view
