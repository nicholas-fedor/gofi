// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package widget puts gofi on the session bus as com.nickfedor.Gofi1 for its Plasma widget: a
// JSON snapshot of what plays, which the widget binds to, and the methods its controls call.
// gofi holds the name whether it runs its own TUI or runs as gofi serve, so the widget follows
// whichever gofi runs, and D-Bus starts gofi serve only when no gofi runs.
package widget
