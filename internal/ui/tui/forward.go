// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// bridge forwards the latest playback state to the program until ctx is canceled or the
// controller stops.
//
// Parameters:
//   - ctx: cancellation for the subscription.
//   - ctrl: the controller whose state is forwarded.
//   - send: hands a message to the program, such as [tea.Program.Send].
func bridge(ctx context.Context, ctrl *playback.Controller, send func(tea.Msg)) {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return
	}

	for st := range states {
		send(stateMsg(st))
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
		err := ctrl.SetStreamTitle(ctx, radio.Name, ref, title)
		if err != nil {
			return
		}
	}
}
