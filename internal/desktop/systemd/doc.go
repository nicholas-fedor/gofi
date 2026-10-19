// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package systemd asks the user's systemd manager, over the session bus, about gofi's user
// service, starts, enables and disables it, and runs programs as transient units of their own.
// gofi itself starts no process. Other systems than Linux have no such service.
package systemd
