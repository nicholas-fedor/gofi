// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"github.com/spf13/pflag"
)

// EpisodesFlags contains the flags of podcast episodes.
type EpisodesFlags struct {
	// Limit is the most episodes listed, newest first, or 0 for every episode.
	Limit int
}

// defaultLimit is how many episodes podcast episodes lists by default.
const defaultLimit = 20

// Bind attaches the podcast episodes flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of podcast episodes.
func (ef *EpisodesFlags) Bind(flags *pflag.FlagSet) {
	// --limit: The most episodes listed.
	flags.IntVarP(&ef.Limit, "limit", "n", defaultLimit, "Most episodes to list, newest first, or 0 for all")
}
