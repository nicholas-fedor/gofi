// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Keys more than one view binds, as [tea.KeyPressMsg.String] names them.
const (
	// enterKey plays or opens what the cursor is on, in every list.
	enterKey = "enter"
	// escKey goes back, or closes what is open.
	escKey = "esc"
	// quitKey quits from anywhere, even while a menu, a dialog or an overlay takes the other
	// keys.
	quitKey = "ctrl+c"
	// spaceKey plays and pauses.
	spaceKey = "space"
	// shuffleKey turns shuffle on and off, from the players' shuffle control too.
	shuffleKey = "s"
	// repeatKey moves to the next repeat mode, from the players' and the Queue view's repeat
	// controls too.
	repeatKey = "r"
	// upKey moves a list cursor up.
	upKey = "up"
	// downKey moves a list cursor down.
	downKey = "down"
	// leftKey seeks back, or moves left where a view lays its rows out across, such as the
	// Artists view's columns and the Albums grid's cards.
	leftKey = "left"
	// rightKey seeks forward, or moves right where a view lays its rows out across.
	rightKey = "right"
	// nextPanelKey moves the focus to the next panel of the full layout. It moves the Search view's
	// focus from the input to the results, and a dialog's focus to its next control.
	nextPanelKey = "tab"
	// addKey adds what the cursor is on to the queue, such as an album, an artist's tracks or a
	// track.
	addKey = "a"
	// addAlbumKey adds the album the cursor is in to the queue, or every album of the artist
	// the cursor is on.
	addAlbumKey = "A"
	// addAlbumShiftKey is addAlbumKey as a terminal reports it without its text.
	addAlbumShiftKey = "shift+a"
)

// call turns a controller call into a command that reports its failure as an errMsg.
//
// Parameters:
//   - fn: the controller call.
//
// Returns:
//   - tea.Cmd: the command.
func (m *Model) call(fn func(ctx context.Context) error) tea.Cmd {
	return m.run(func(ctx context.Context) tea.Msg {
		err := fn(ctx)
		if err != nil {
			return errMsg{err: err}
		}

		return nil
	})
}

// adjust handles the keys that seek and change the volume, and passes the rest to the open list.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) adjust(key string) tea.Cmd {
	switch key {
	case leftKey, rightKey, "shift+left", "shift+right":
		return m.seek(key)
	case "+", "=", "-":
		return m.volume(key)
	case "m":
		return m.mute()
	default:
		if browses(modeFor(m.width, m.height)) {
			return m.browse(key)
		}

		return m.upNextKey(key)
	}
}

// jump plays the up next entry under the cursor.
//
// Returns:
//   - tea.Cmd: the jump command, or nil when the list is empty.
func (m *Model) jump() tea.Cmd {
	next := upNext(&m.state)
	if m.view.cursor >= len(next) {
		return nil
	}

	return m.jumpTo(next[m.view.cursor].ID)
}

// jumpTo plays a queue entry.
//
// Parameters:
//   - id: the entry's ID.
//
// Returns:
//   - tea.Cmd: the jump command.
func (m *Model) jumpTo(id uint64) tea.Cmd {
	ctrl := m.ctrl

	return m.call(func(ctx context.Context) error { return ctrl.Jump(ctx, id) })
}

// key handles a key press and returns the command it starts, if any. The open source or sort menu
// takes every key press. Otherwise ctrl+r refreshes the active source from any tab, or the
// Playlists view's source while that view shows, as the keymap's global keys do.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) key(key string) tea.Cmd {
	if cmd, ok := m.menuKey(key); ok {
		return cmd
	}

	switch key {
	case "q", "ctrl+c":
		return tea.Quit
	case refreshKey:
		return m.refreshSource()
	case "space":
		return m.call(m.ctrl.Toggle)
	case "n":
		return m.call(m.ctrl.Next)
	case "p":
		return m.call(m.ctrl.Prev)
	case "s":
		return m.call(func(ctx context.Context) error {
			return m.ctrl.SetShuffle(ctx, !m.state.Shuffle)
		})
	case "r":
		next := nextRepeat(m.state.Repeat)

		return m.call(func(ctx context.Context) error { return m.ctrl.SetRepeat(ctx, next) })
	default:
		return m.adjust(key)
	}
}

// upNextKey handles the keys of the mini player's up next list.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the jump command for enter, or nil.
func (m *Model) upNextKey(key string) tea.Cmd {
	if key == enterKey {
		return m.jump()
	}

	m.view.cursor = moved(m.view.cursor, len(upNext(&m.state)), 0, key)

	return nil
}

// mute silences output, or restores the volume from before the mute.
//
// Returns:
//   - tea.Cmd: the volume command.
func (m *Model) mute() tea.Cmd {
	target := 0.0

	if m.unmuted > 0 {
		target, m.unmuted = m.unmuted, 0
	} else if m.state.Volume > 0 {
		m.unmuted = m.state.Volume
	}

	return m.call(func(ctx context.Context) error { return m.ctrl.SetVolume(ctx, target) })
}

// seek moves the position for an arrow key.
//
// Parameters:
//   - key: the arrow key press.
//
// Returns:
//   - tea.Cmd: the seek command.
func (m *Model) seek(key string) tea.Cmd {
	step := map[string]time.Duration{
		leftKey: -seekStep, rightKey: seekStep, "shift+left": -seekJump, "shift+right": seekJump,
	}[key]
	target := max(m.state.Position+step, 0)

	return m.call(func(ctx context.Context) error { return m.ctrl.Seek(ctx, target) })
}

// volume changes the volume for a volume key, and ends mute.
//
// Parameters:
//   - key: the volume key press.
//
// Returns:
//   - tea.Cmd: the volume command.
func (m *Model) volume(key string) tea.Cmd {
	step := volumeStep
	if key == "-" {
		step = -volumeStep
	}

	target := min(max(m.state.Volume+step, 0), 1)

	m.unmuted = 0

	return m.call(func(ctx context.Context) error { return m.ctrl.SetVolume(ctx, target) })
}

// nextRepeat cycles off, all, one.
//
// Parameters:
//   - mode: the current repeat mode.
//
// Returns:
//   - playback.Repeat: the mode after mode.
func nextRepeat(mode playback.Repeat) playback.Repeat {
	switch mode {
	case playback.RepeatOff:
		return playback.RepeatAll
	case playback.RepeatAll:
		return playback.RepeatOne
	case playback.RepeatOne:
		return playback.RepeatOff
	default:
		return playback.RepeatOff
	}
}
