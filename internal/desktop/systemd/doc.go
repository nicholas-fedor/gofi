// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package systemd asks the user's systemd manager, over the session bus, about gofi's user
// service and starts it. It runs no programs. Other systems than Linux have no such service.
package systemd
