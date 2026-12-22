// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"github.com/spf13/pflag"
)

// InitFlags contains the flags of auth init.
type InitFlags struct {
	// Backend is keyring or file.
	Backend string
}

// Bind attaches the auth init flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set.
func (af *InitFlags) Bind(flags *pflag.FlagSet) {
	// --backend is where credentials are stored.
	flags.StringVarP(&af.Backend, "backend", "", "keyring",
		"Where to store credentials: keyring or file")
}
