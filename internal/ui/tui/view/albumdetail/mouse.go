// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// RowZone is a track row of a detail. A click selects it, a double-click plays from it, and the
// wheel moves the cursor.
type RowZone struct {
	// Index is the track's place in the list.
	Index int
}

// PlayZone is the Play or the Shuffle button of a detail.
type PlayZone struct {
	// Shuffle reports whether the button turns shuffle on before it plays.
	Shuffle bool
}

// AddZone is the Add to queue button of a detail.
type AddZone struct{}

// BackZone is the back hint of a detail, which goes back to the list it opened from.
type BackZone struct{}

// Play plays items from the first as the button does: the Shuffle button turns shuffle on first.
//
// Parameters:
//   - call: runs the controller calls outside the update loop and reports their failure.
//   - ctrl: the controller.
//   - items: the items to play.
//
// Returns:
//   - tea.Cmd: the play command, or nil when there is nothing to play.
func (z PlayZone) Play(
	call func(fn func(ctx context.Context) error) tea.Cmd, ctrl Controls, items []playback.Item,
) tea.Cmd {
	if len(items) == 0 {
		return nil
	}

	shuffle := z.Shuffle

	return call(func(ctx context.Context) error {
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

// Click acts on a click of one of the album detail's zones: a row selects its track, Play and
// Shuffle play the album from its first track, Shuffle with shuffle turned on first, Add to queue
// adds the album, as A does, and the back hint asks the caller to go back to the album list, as
// esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the album detail's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case RowZone:
		s.list.Point(zone.Index)

		return nil, true
	case PlayZone:
		if len(s.list.Tracks) == 0 {
			return nil, true
		}

		return zone.Play(s.deps.Call, s.deps.Ctrl, sources.QueueItems(s.list.Tracks)), true
	case AddZone:
		return s.addAlbum(), true
	case BackZone:
		return Back, true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a track row: it selects the track and plays the album
// from it, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is one the album detail plays from.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	s.list.Point(zone.Index)

	return s.play(), true
}

// Scroll acts on a step of the wheel over a track row: it moves the cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since moving the cursor starts nothing.
//   - bool: whether the zone is one the album detail scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	s.list.Move(key)

	return nil, true
}
