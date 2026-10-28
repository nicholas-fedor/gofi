// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/confirm"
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

// Bind attaches the playlist play flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of playlist play.
func (pf *PlayFlags) Bind(flags *pflag.FlagSet) {
	// --shuffle, -s: Turn shuffle on and start at a random entry.
	flags.BoolVarP(&pf.Shuffle, "shuffle", "s", false, "Turn shuffle on and start at a random track")
}
