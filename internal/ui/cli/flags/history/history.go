// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/confirm"
)

// Flags contains the flags of history.
type Flags struct {
	// Limit is the most plays to list, or 0 for every play.
	Limit int
}

// ClearFlags contains the flags of history clear.
type ClearFlags struct {
	// Flags holds --yes, which clears without asking.
	confirm.Flags
}

// DefaultLimit is how many plays history lists without --limit.
const DefaultLimit = 50

// Bind attaches the history flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of history.
func (f *Flags) Bind(flags *pflag.FlagSet) {
	// --limit, -n: The most plays to list.
	flags.IntVarP(&f.Limit, "limit", "n", DefaultLimit, "The most plays to list, newest first, or 0 for every play")
}

// Bind attaches the history clear flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of history clear.
func (cf *ClearFlags) Bind(flags *pflag.FlagSet) {
	// --yes, -y: Clear without asking.
	cf.Flags.Bind(flags, "Clear")
}
