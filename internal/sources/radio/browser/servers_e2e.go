// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package browser

import (
	"os"
)

// ServersEnv names the variable a gofi built for the end-to-end tests reads a radio-browser
// server's base URL from, so the tests search a fake directory. Only the e2e build reads it.
const ServersEnv = "GOFI_E2E_RADIO_BROWSER"

// defaultServers returns the servers gofi uses in place of the ones DNS names: the one
// ServersEnv names in the e2e build.
//
// Returns:
//   - []string: the server ServersEnv names, or nil when it names none, so DNS finds them.
func defaultServers() []string {
	if base := os.Getenv(ServersEnv); base != "" {
		return []string{base}
	}

	return nil
}
