// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"github.com/spf13/pflag"
)

// AddFlags contains the flags of radio add. The station's stream reports its codec, bitrate, and
// description, so only what a stream cannot say has a flag.
type AddFlags struct {
	// Genre is the station's genre.
	Genre string
	// Country is the station's two-letter country code.
	Country string
	// Logo is the link to the station's logo.
	Logo string
	// FromBrowser is the radio-browser.info ID of the station to add, or "" to add one by its
	// stream URL.
	FromBrowser string
}

// Bind attaches the radio add flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of radio add.
func (af *AddFlags) Bind(flags *pflag.FlagSet) {
	// --genre is the station's genre.
	flags.StringVarP(&af.Genre, "genre", "", "", "Genre of the station")
	// --country is the station's two-letter country code.
	flags.StringVarP(&af.Country, "country", "", "", "Two-letter country code of the station")
	// --logo is the link to the station's logo.
	flags.StringVarP(&af.Logo, "logo", "", "", "Link to the station's logo")
	// --from-browser is the radio-browser.info station to add.
	flags.StringVarP(&af.FromBrowser, "from-browser", "", "",
		"Add the radio-browser.info station with this ID from gofi radio search")
}
