// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cover

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// CoverKey hands a key press to what covers the open tab of the compact and full layouts, before
// the open view and the global keys see it.
//
// Esc clears the toasts while any show. The Settings and Now playing views take their own keys and
// drop the keys of the tab they hide. The keys that open another view close them first. The
// settings key opens the Settings view in place of the Now playing view, and the Now playing key
// opens that view. The log key opens Settings on its Log section, on the entry of the newest
// toast's failure. When open, the source and sort menus and the Sources view's remove dialog take
// the key instead, and so does the mini layout.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key goes no further.
func (c *Cover) CoverKey(key string, width, height int) (tea.Cmd, bool) {
	if c.MenuOpen() || !layout.Browses(layout.For(width, height)) {
		return nil, false
	}

	if c.toasts.Key(key) {
		return nil, true
	}

	if c.settings != nil {
		return c.settingsKey(key, width, height)
	}

	if key == keymap.Settings {
		c.nowPlaying.Close()

		return c.openSettings(width, height), true
	}

	if key == keymap.Log {
		return c.OpenLog(c.toasts.TakeFailure(), width, height), true
	}

	if cmd, ok := c.playingListKey(key); ok {
		return cmd, true
	}

	return c.nowPlayingKey(key)
}

// playingListKey handles the keys of the Now playing view that act on what plays.
//
// The favorite key marks or unmarks it, and the add to playlist key opens the Add to playlist menu
// for it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view shows and the key was one of them.
func (c *Cover) playingListKey(key string) (tea.Cmd, bool) {
	if !c.nowPlaying.Showing() {
		return nil, false
	}

	switch key {
	case keymap.Favorite:
		return c.favorite(), true
	case keymap.AddTo, keymap.AddToShift:
		return c.openAddTo(), true
	default:
		return nil, false
	}
}

// settingsKey handles a key press while the Settings view shows.
//
// The view takes its own keys. Esc with no preview to put back and the settings key close it. The
// log key shows the Log section. The keys that open another view close it too and put back a
// preview that was not kept. Then they open that view. The global and playback keys are left to
// the TUI, and every other key does nothing.
//
// Parameters:
//   - key: the key press.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the write of a kept theme, or nil.
//   - bool: whether the key goes no further.
func (c *Cover) settingsKey(key string, width, height int) (tea.Cmd, bool) {
	if cmd, ok := c.settings.Key(key, ""); ok {
		return cmd, true
	}

	switch {
	case key == keymap.Esc, key == keymap.Settings:
		c.CloseSettings()

		return nil, true
	case key == keymap.Log:
		return c.OpenLog(c.toasts.TakeFailure(), width, height), true
	case coverLeaves(key):
		c.CloseSettings()

		return c.CoverKey(key, width, height)
	default:
		return nil, !coverPasses(key)
	}
}

// nowPlayingKey handles a key press for the Now playing view.
//
// The view key opens the view, and while it shows, the view key and esc close it. The open view
// leaves only the global and playback keys to the TUI, and the hidden tab's list keys do nothing.
// The keys that open another view or the source menu close the view first and are then left to
// the TUI.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the view starts, such as the fetch of the lyrics, or nil.
//   - bool: whether the view took the key, so the TUI must not handle it.
func (c *Cover) nowPlayingKey(key string) (tea.Cmd, bool) {
	now := c.nowPlaying
	if !now.Showing() {
		return now.Key(key, "")
	}

	if cmd, used := now.Key(key, ""); used {
		return cmd, true
	}

	if coverLeaves(key) {
		now.Close()

		return nil, false
	}

	return nil, !coverPasses(key)
}

// coverLeaves reports whether a key opens a view that takes the place of the Now playing or the
// Settings view: a library view, the Search view, Settings, Now playing, the place of what plays,
// or the source or sort menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key closes the view that covers the open tab.
func coverLeaves(key string) bool {
	switch key {
	case keymap.Search, keymap.Settings, keymap.NowPlaying, keymap.ShowPlaying, keymap.SourceMenu, keymap.SortMenu:
		return true
	default:
		_, ok := view.TabFor(key)

		return ok
	}
}

// coverPasses reports whether a key is left to the TUI while the Now playing or the Settings view
// covers the open tab, as the keymap board's global and playback keys are.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the TUI handles the key.
func coverPasses(key string) bool {
	switch key {
	case keymap.Space, keymap.Next, keymap.Prev, keymap.Left, keymap.Right, keymap.JumpBack, keymap.JumpForward,
		keymap.VolumeUp, keymap.VolumeUpPlain, keymap.VolumeDown, keymap.Mute, keymap.Shuffle, keymap.Repeat:
		return true
	case keymap.Help, keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit, keymap.Refresh,
		keymap.NextFocus, keymap.PrevFocus:
		return true
	default:
		return false
	}
}
