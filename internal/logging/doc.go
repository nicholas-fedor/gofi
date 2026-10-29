// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package logging writes gofi's log to a file and never to the terminal, which the TUI owns.
// While the TUI runs, what libraries print with the standard logger goes to that file too.
package logging
