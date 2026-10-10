// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
)

// RadioBrowserEnv returns the variable that points a gofi built with the e2e tag at a fake
// radio-browser.info server, such as the one package browsertest serves, for [Options.Env]. Other
// builds never read it, and find the directory's servers through DNS.
//
// Parameters:
//   - url: the fake's base URL.
//
// Returns:
//   - string: the KEY=value entry.
func RadioBrowserEnv(url string) string {
	return browser.ServersEnv + "=" + url
}
