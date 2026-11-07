// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"github.com/spf13/pflag"
)

// ImportFlags contains the flags of theme import.
type ImportFlags struct {
	// KeepOriginal keeps the file's colors as they are, without the changes the contrast policy
	// asks for.
	KeepOriginal bool
}

// Bind attaches the theme import flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of theme import.
func (f *ImportFlags) Bind(flags *pflag.FlagSet) {
	// --keep-original: Keep the file's colors as they are.
	flags.BoolVarP(&f.KeepOriginal, "keep-original", "", false,
		"Keep the file's colours as they are, without the changes for contrast") //nolint:misspell // gofi's copy.
}
