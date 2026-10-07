// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/spf13/pflag"
)

// AddFlags contains the flags of source add.
type AddFlags struct {
	// User is the account name on the server.
	User string
	// APIKey logs in with an API key instead of a password.
	APIKey bool
}

// Bind attaches the source add flags to the provided flag set.
func (af *AddFlags) Bind(flags *pflag.FlagSet) {
	af.BindUser(flags)
	// --api-key: Log in with an API key.
	flags.BoolVarP(&af.APIKey, "api-key", "", false, "Log in with an API key instead of a password")
}

// BindUser attaches only the user flag, for servers that log in with a password alone.
func (af *AddFlags) BindUser(flags *pflag.FlagSet) {
	// --user, -u: The account name on the server.
	flags.StringVarP(&af.User, "user", "u", "", "Account name on the server")
}
