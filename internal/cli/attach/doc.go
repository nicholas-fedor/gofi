// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package attach opens the TUI of gofi serve on the terminal gofi starts in. gofi serve is the
// gofi running in the background. When gofi serve is not running but its systemd user service is
// installed, the package starts the service first.
package attach
