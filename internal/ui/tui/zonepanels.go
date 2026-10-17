// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// queueRowZone is a row of the Queue view.
type queueRowZone struct {
	// index is the entry's position in play order.
	index int
}

// queueToolZone is a button of the Queue view's toolbar that does what its key does.
type queueToolZone struct {
	// key is the Queue view's key the button stands for.
	key string
}

// radioRowZone is a station row of the Radio view.
type radioRowZone struct {
	// index is the station's place in the list.
	index int
}

// radioButtonZone is a button of the Radio view's border that does what its key does.
type radioButtonZone struct {
	// key is the Radio view's key the button stands for.
	key string
}

// detailPlayZone is the Play or the Shuffle button of the album detail.
type detailPlayZone struct {
	// shuffle reports whether the button turns shuffle on before it plays.
	shuffle bool
}

// detailAddZone is the Add to queue button of the album detail.
type detailAddZone struct{}

// detailBackZone is the back hint of the album detail, which goes back to the album list.
type detailBackZone struct{}

// sourceCardZone is a card of the Sources view.
type sourceCardZone struct {
	// index is the card's place in the list.
	index int
}

// cardButtonZone is a button on a card of the Sources view, such as Test or Sign in.
type cardButtonZone struct {
	// label is the button's label.
	label string
	// index is the card's place in the list.
	index int
}

// The panels' rows take clicks, double-clicks and the wheel, and their buttons take clicks.
var (
	_ clicker  = queueRowZone{index: 0}
	_ opener   = queueRowZone{index: 0}
	_ scroller = queueRowZone{index: 0}
	_ clicker  = queueToolZone{key: ""}
	_ clicker  = radioRowZone{index: 0}
	_ opener   = radioRowZone{index: 0}
	_ scroller = radioRowZone{index: 0}
	_ clicker  = radioButtonZone{key: ""}
	_ clicker  = detailPlayZone{shuffle: false}
	_ clicker  = detailAddZone{}
	_ clicker  = detailBackZone{}
	_ clicker  = sourceCardZone{index: 0}
	_ opener   = sourceCardZone{index: 0}
	_ scroller = sourceCardZone{index: 0}
	_ clicker  = cardButtonZone{label: "", index: 0}
)

// click selects the entry.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z queueRowZone) click(model *Model) tea.Cmd {
	model.view.queue.point(&model.state, z.index)

	return nil
}

// open plays the entry, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the jump command, or nil.
func (z queueRowZone) open(model *Model) tea.Cmd {
	z.click(model)

	cmd, _ := model.view.queue.key(keymap.Enter, &model.state)

	return cmd
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (queueRowZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.view.queue.key(key, &model.state)

	return cmd
}

// click does what the button's key does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the controller command.
func (z queueToolZone) click(model *Model) tea.Cmd {
	cmd, _ := model.view.queue.key(z.key, &model.state)

	return cmd
}

// click selects the station.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z radioRowZone) click(model *Model) tea.Cmd {
	radio := model.view.radio

	radio.pos.Point(z.index, radio.listRows(), len(radio.stations))

	return nil
}

// open plays the station, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
func (z radioRowZone) open(model *Model) tea.Cmd {
	z.click(model)

	cmd, _ := model.view.radio.key(keymap.Enter)

	return cmd
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (radioRowZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.view.radio.key(key)

	return cmd
}

// click does what the button's key does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (z radioButtonZone) click(model *Model) tea.Cmd {
	cmd, _ := model.radioKey(z.key)

	return cmd
}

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

// click focuses the card.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z sourceCardZone) click(model *Model) tea.Cmd {
	model.view.sources.cursor = z.index

	return nil
}

// open tests the card's server, or asks to sign in to it, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a signInMsg, or nil.
func (z sourceCardZone) open(model *Model) tea.Cmd {
	model.view.sources.cursor = z.index

	return model.view.sources.press()
}

// scroll moves between the cards, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (sourceCardZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.view.sources.key(key)

	return cmd
}

// click focuses the card and presses the button: Test tests the source and Sign in asks to sign
// in to it.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a signInMsg, or nil.
func (z cardButtonZone) click(model *Model) tea.Cmd {
	model.view.sources.cursor = z.index

	return model.view.sources.pressButton(z.label)
}
