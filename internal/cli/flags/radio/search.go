// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"github.com/spf13/pflag"
)

// SearchFlags contains the flags of radio search.
type SearchFlags struct {
	// Tag matches one of the station's tags.
	Tag string
	// Country is a two-letter country code or a part of a country's name.
	Country string
	// Language matches a language the station speaks.
	Language string
	// Codec matches the stream's codec.
	Codec string
	// Order sorts the stations: votes, clicks or name.
	Order string
	// Limit is the most stations shown.
	Limit int
}

// BrowseFlags contains the flags of radio browse.
type BrowseFlags struct {
	// Limit is the most entries shown, or 0 for every one.
	Limit int
}

// Flag defaults.
const (
	// defaultSearchLimit is how many stations a search shows unless told otherwise.
	defaultSearchLimit = 20
	// defaultOrder sorts the stations most voted first.
	defaultOrder = "votes"
)

// Bind attaches the radio search flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of radio search.
func (sf *SearchFlags) Bind(flags *pflag.FlagSet) {
	// --tag: A tag the station has.
	flags.StringVarP(&sf.Tag, "tag", "", "", "Only stations with this tag, such as jazz")
	// --country: The station's country.
	flags.StringVarP(&sf.Country, "country", "", "",
		"Only stations from this country: a two-letter code, such as FR, or part of its name")
	// --language: A language the station speaks.
	flags.StringVarP(&sf.Language, "language", "", "", "Only stations in this language, such as french")
	// --codec: The stream's codec.
	flags.StringVarP(&sf.Codec, "codec", "", "", "Only stations streaming this codec, such as MP3 or FLAC")
	// --order: How the stations sort.
	flags.StringVarP(&sf.Order, "order", "", defaultOrder,
		"Sort by votes or clicks, most first, or by name")
	// --limit: How many stations to show.
	flags.IntVarP(&sf.Limit, "limit", "", defaultSearchLimit, "Most stations to list, from 1 to 1000")
}

// Bind attaches the radio browse flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of radio browse.
func (bf *BrowseFlags) Bind(flags *pflag.FlagSet) {
	// --limit: How many entries to show.
	flags.IntVarP(&bf.Limit, "limit", "", 0, "Most entries to list, or 0 for every entry")
}
