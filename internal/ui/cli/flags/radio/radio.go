// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"github.com/spf13/pflag"
)

// AddFlags contains the flags of radio add. The station's stream reports its codec, bitrate and
// description, so only what a stream cannot say has a flag.
type AddFlags struct {
	// Genre is the station's genre.
	Genre string
	// Country is the station's two-letter country code.
	Country string
}

// Bind attaches the radio add flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of radio add.
func (af *AddFlags) Bind(flags *pflag.FlagSet) {
	// --genre: The station's genre.
	flags.StringVarP(&af.Genre, "genre", "", "", "Genre of the station, such as \"Ambient / downtempo\"")
	// --country: The station's two-letter country code.
	flags.StringVarP(&af.Country, "country", "", "", "Two-letter country code of the station, such as US")
}
