// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// sourcesListedMsg carries what the source registry lists after a change, such as a source
// gofi source added, edited or removed through the running gofi.
type sourcesListedMsg struct {
	// listing is what the registry lists.
	listing source.Listing
}

// forwardListings hands each listing of the source registry to the program as a
// sourcesListedMsg, until ctx ends or the registry closes the channel.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - listings: the registry's listings, or nil for a model built without a registry.
//   - send: hands a message to the program.
func forwardListings(ctx context.Context, listings <-chan source.Listing, send func(tea.Msg)) {
	if listings == nil {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case listing, ok := <-listings:
			if !ok {
				return
			}

			send(sourcesListedMsg{listing: listing})
		}
	}
}

// takeListing lists the sources as the registry lists them now. A removed active source makes
// the first one active, and the views list it.
//
// Parameters:
//   - msg: the registry's listing.
//
// Returns:
//   - tea.Cmd: the listing of the new active source, or nil when the active source stays.
func (m *Model) takeListing(msg *sourcesListedMsg) tea.Cmd {
	return m.sourcesChanged(sourcesview.ChangedMsg{Switched: m.lineup.take(&msg.listing)})
}
