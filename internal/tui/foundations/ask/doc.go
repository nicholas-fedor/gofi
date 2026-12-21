// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ask holds what the parts of the TUI ask of each other, and how work leaves the update
// loop. The views, the dialogs, the marks, and the live feed send these messages, so none of them
// imports another's package.
package ask
