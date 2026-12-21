// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"github.com/spf13/pflag"
)

// AddFlags contains the flags of podcast add.
type AddFlags struct {
	// Private keeps the feed's URL in the secrets store. It is for a feed whose token is in its
	// path, where nothing marks it private.
	Private bool
}

// EpisodesFlags contains the flags of podcast episodes.
type EpisodesFlags struct {
	// Limit is the most episodes listed, newest first, or 0 for every episode.
	Limit int
}

// ExportFlags contains the flags of podcast export.
type ExportFlags struct {
	// WithCredentials writes the private feeds too, with their full URLs.
	WithCredentials bool
}

// PlayFlags contains the flags of podcast play.
type PlayFlags struct {
	// Episode names the episode by its number in podcast episodes or its title, or is "" for the
	// one to play next.
	Episode string
}

// defaultLimit is how many episodes the command that lists a podcast's episodes shows by default.
const defaultLimit = 20

// Bind attaches the podcast add flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of podcast add.
func (af *AddFlags) Bind(flags *pflag.FlagSet) {
	// --private keeps the URL in the secrets store.
	flags.BoolVar(&af.Private, "private", false,
		"Mark a feed as private when its token is in the path (with -)")
}

// Bind attaches the podcast episodes flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of podcast episodes.
func (ef *EpisodesFlags) Bind(flags *pflag.FlagSet) {
	// --limit (-n) is the most episodes listed.
	flags.IntVarP(&ef.Limit, "limit", "n", defaultLimit, "Most episodes to list (0 lists all)")
}

// Bind attaches the podcast export flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of podcast export.
func (xf *ExportFlags) Bind(flags *pflag.FlagSet) {
	// --with-credentials writes the private feeds with their full URLs.
	flags.BoolVar(&xf.WithCredentials, "with-credentials", false,
		"Include private feeds with their access tokens")
}

// Bind attaches the podcast play flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of podcast play.
func (pf *PlayFlags) Bind(flags *pflag.FlagSet) {
	// --episode (-e) is the episode to play.
	flags.StringVarP(&pf.Episode, "episode", "e", "",
		"Title of the episode or its number in podcast episodes (1 is the newest)")
}
