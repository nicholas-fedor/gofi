// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package systemd talks to the user's systemd manager over the session bus. It asks about gofi's
// user service, and it starts, enables and disables that service. It also runs programs as
// transient units of their own. gofi itself starts no process. Other systems than Linux have no
// such service.
package systemd
