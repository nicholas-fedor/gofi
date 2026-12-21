// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package platform describes which of gofi's desktop features a system supports. From it the TUI
// offers only the settings that do something there. The composition root fills it in from the
// packages that know, which are the session bus integrations and the IPC socket.
package platform
