// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/cli/confirm"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// AddFlags contains the flags of playlist add, of which one is given.
type AddFlags struct {
	// Current adds the item being heard.
	Current bool
	// Queue adds every queued item, in play order.
	Queue bool
}

// DeleteFlags contains the flags of playlist delete.
type DeleteFlags struct {
	// Flags holds --yes, which deletes without asking.
	confirm.Flags
}

// ListFlags contains the flags of playlist list.
type ListFlags struct {
	// Sort names the order of the playlists, one of those the help of --sort names.
	Sort string
}

// PlayFlags contains the flags of playlist play.
type PlayFlags struct {
	// Shuffle turns shuffle on and starts at a random entry.
	Shuffle bool
}

// The flags of playlist add.
const (
	// CurrentFlag names the flag that adds the item being heard.
	CurrentFlag = "current"
	// QueueFlag names the flag that adds every queued item.
	QueueFlag = "queue"
)

// Bind attaches the playlist add flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of playlist add.
func (af *AddFlags) Bind(flags *pflag.FlagSet) {
	// --current, -c: Add the item being heard.
	flags.BoolVarP(&af.Current, CurrentFlag, "c", false, "Add the track playing, or the one the queue stopped on")
	// --queue, -q: Add every queued item.
	flags.BoolVarP(&af.Queue, QueueFlag, "q", false, "Add every track in the queue, in play order")
}

// Bind attaches the playlist delete flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of playlist delete.
func (df *DeleteFlags) Bind(flags *pflag.FlagSet) {
	// --yes, -y: Delete without asking.
	df.Flags.Bind(flags, "Delete")
}

// Bind attaches the playlist list flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of playlist list.
func (lf *ListFlags) Bind(flags *pflag.FlagSet) {
	// --sort: The order of the playlists.
	flags.StringVarP(&lf.Sort, "sort", "", playlists.DefaultSort.String(),
		"Order of the playlists: "+playlists.SortNames())
}

// Bind attaches the playlist play flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of playlist play.
func (pf *PlayFlags) Bind(flags *pflag.FlagSet) {
	// --shuffle, -s: Turn shuffle on and start at a random entry.
	flags.BoolVarP(&pf.Shuffle, "shuffle", "s", false, "Turn shuffle on and start at a random track")
}
