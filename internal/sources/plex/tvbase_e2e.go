// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package plex

import (
	"cmp"
	"os"
)

// TVEnv names the variable a gofi built for the end-to-end tests reads plex.tv's address from,
// so the tests sign in to a fake plex.tv. Only the e2e build reads it.
const TVEnv = "GOFI_E2E_PLEX_TV"

// TVBase returns the address of plex.tv, which gofi signs in to Plex through and asks for an
// account's servers: the address TVEnv names in the e2e build.
//
// Returns:
//   - string: the address TVEnv names, or [DefaultTV] when it names none.
func TVBase() string {
	return cmp.Or(os.Getenv(TVEnv), DefaultTV)
}
