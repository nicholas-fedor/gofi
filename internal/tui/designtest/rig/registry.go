// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Put lists a source in place of any with its key, as an add, a sign-in again or an edit puts it
// in the registry.
//
// The TUI takes the listing that follows, as the running program does. Every command that
// listing starts runs.
//
// Parameters:
//   - conn: the source.
func (r *Rig) Put(conn *source.Connection) {
	r.tb.Helper()

	r.sources.Put(conn)
	r.relist("put")
}

// Remove takes the source with key out of the registry, as a removal through the running gofi
// does.
//
// The TUI takes the listing that follows, as the running program does. Every command that
// listing starts runs.
//
// Parameters:
//   - key: the source's key.
func (r *Rig) Remove(key string) {
	r.tb.Helper()

	r.sources.Remove(key)
	r.relist("removal")
}

// relist hands the TUI the listing the registry publishes after a change and runs every command
// it starts.
//
// It fails the test when the registry publishes none.
//
// Parameters:
//   - change: the change, such as put or removal, as the failure names it.
func (r *Rig) relist(change string) {
	r.tb.Helper()

	select {
	case listing := <-r.listings:
		r.Send(ask.ListedMsg{Listing: listing})
	default:
		require.Fail(r.tb, "the registry publishes no listing after a "+change)
	}
}
