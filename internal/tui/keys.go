// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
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
	case keymap.Left, keymap.Right, keymap.JumpBack, keymap.JumpForward:
		return m.seek(key)
	case keymap.VolumeUp, keymap.VolumeUpPlain, keymap.VolumeDown:
		return m.volume(key)
	case keymap.Mute:
		return m.mute()
	default:
		if layout.Browses(layout.For(m.width, m.height)) {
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
	next := m.state.UpNext()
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
	case keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		return tea.Quit
	case keymap.Refresh:
		return m.refreshSource()
	case keymap.Space:
		return m.call(m.ctrl.Toggle)
	case keymap.Next:
		return m.call(m.ctrl.Next)
	case keymap.Prev:
		return m.call(m.ctrl.Prev)
	case keymap.Shuffle:
		return m.call(func(ctx context.Context) error {
			return m.ctrl.SetShuffle(ctx, !m.state.Shuffle)
		})
	case keymap.Repeat:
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
	if key == keymap.Enter {
		return m.jump()
	}

	m.view.cursor = paging.Moved(m.view.cursor, len(m.state.UpNext()), 0, key)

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
		keymap.Left: -seekStep, keymap.Right: seekStep, keymap.JumpBack: -seekJump, keymap.JumpForward: seekJump,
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
	if key == keymap.VolumeDown {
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
//   - queue.Repeat: the mode after mode.
func nextRepeat(mode queue.Repeat) queue.Repeat {
	switch mode {
	case queue.RepeatOff:
		return queue.RepeatAll
	case queue.RepeatAll:
		return queue.RepeatOne
	case queue.RepeatOne:
		return queue.RepeatOff
	default:
		return queue.RepeatOff
	}
}
