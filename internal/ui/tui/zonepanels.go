// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// detailPlayZone is the Play or the Shuffle button of the album detail.
type detailPlayZone struct {
	// shuffle reports whether the button turns shuffle on before it plays.
	shuffle bool
}

// detailAddZone is the Add to queue button of the album detail.
type detailAddZone struct{}

// detailBackZone is the back hint of the album detail, which goes back to the album list.
type detailBackZone struct{}

// The album detail's buttons take clicks.
var (
	_ clicker = detailPlayZone{shuffle: false}
	_ clicker = detailAddZone{}
	_ clicker = detailBackZone{}
)

// click plays the album from its first track, with shuffle turned on first for the Shuffle
// button.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded or none can play.
func (z detailPlayZone) click(model *Model) tea.Cmd {
	detail := model.view.openShelf().detail
	if detail == nil || len(detail.tracks) == 0 {
		return nil
	}

	items, ctrl, shuffle := detail.queue(), model.ctrl, z.shuffle
	if len(items) == 0 {
		return nil
	}

	return model.call(func(ctx context.Context) error {
		if shuffle {
			err := ctrl.SetShuffle(ctx, true)
			if err != nil {
				return fmt.Errorf("shuffle: %w", err)
			}
		}

		err := ctrl.Play(ctx, items, 0)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// click adds the whole album to the queue, as A does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (detailAddZone) click(model *Model) tea.Cmd {
	detail := model.view.openShelf().detail
	if detail == nil {
		return nil
	}

	return detail.addAlbum()
}

// click goes back to the album list, as esc does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (detailBackZone) click(model *Model) tea.Cmd {
	model.view.openShelf().detail = nil

	return nil
}
