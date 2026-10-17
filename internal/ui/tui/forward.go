// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// bridge forwards the latest playback state and the scrobbler's latest report to the program
// until ctx is canceled or the controller stops.
//
// Parameters:
//   - ctx: cancellation for the subscription.
//   - ctrl: the controller whose state is forwarded.
//   - reports: the scrobbler's reports, such as [scrobble.Feed.Reports] gives them.
//   - send: hands a message to the program, such as [tea.Program.Send].
func bridge(ctx context.Context, ctrl *playback.Controller, reports <-chan scrobble.Report, send func(tea.Msg)) {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return
	}

	for {
		select {
		case st, ok := <-states:
			if !ok {
				return
			}

			send(stateMsg(st))
		case report := <-reports:
			send(scrobbleStatusMsg(report))
		}
	}
}

// forwardTitles hands what radio stations say is on air to the controller until ctx ends.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - titles: the title box the radio source fills.
//   - ctrl: the controller that shows the titles.
func forwardTitles(ctx context.Context, titles *radio.Titles, ctrl *playback.Controller) {
	for {
		ref, title, ok := titles.Next(ctx)
		if !ok {
			return
		}

		// A controller that takes no more commands has stopped, and the run is ending.
		err := ctrl.SetStreamTitle(ctx, sources.RadioKey, ref, title)
		if err != nil {
			return
		}
	}
}
