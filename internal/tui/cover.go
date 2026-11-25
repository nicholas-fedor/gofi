// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// coverKey hands a key press to what covers the open tab of the compact and full layouts, before
// the open view and the global keys see it. Esc clears the toasts while any show. The Settings and
// Now playing views take their own keys and drop the keys of the tab they hide. The keys that open
// another view close them first. The settings key opens the Settings view in place of the Now
// playing view, and the Now playing key opens that view. When open, the source and sort menus and
// the Sources view's remove dialog take the key instead, and so does the mini layout.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key goes no further.
func (m *Model) coverKey(key string) (tea.Cmd, bool) {
	if m.view.menuOpen() || !layout.Browses(layout.For(m.width, m.height)) {
		return nil, false
	}

	if m.view.toasts.Key(key) {
		return nil, true
	}

	if m.view.settings != nil {
		return m.settingsKey(key)
	}

	if key == keymap.Settings {
		m.view.nowPlaying.Close()

		return m.openSettings(), true
	}

	if cmd, ok := m.playingListKey(key); ok {
		return cmd, true
	}

	return nil, m.nowPlayingKey(key)
}

// playingListKey handles the keys of the Now playing view that act on what plays: the favorite
// key marks or unmarks it, and the add to playlist key opens the Add to playlist menu for it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view shows and the key was one of them.
func (m *Model) playingListKey(key string) (tea.Cmd, bool) {
	if !m.view.nowPlaying.Showing() {
		return nil, false
	}

	switch key {
	case keymap.Favorite:
		return m.toggleFavorite(), true
	case keymap.AddTo, keymap.AddToShift:
		return m.openAddTo(), true
	default:
		return nil, false
	}
}

// settingsKey handles a key press while the Settings view shows. The view takes its own keys. Esc
// with no preview to put back and the settings key close it. The keys that open another view close
// it too and put back a preview that was not kept. Then they open that view. The global and
// playback keys reach the model, and every other key does nothing.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the write of a kept theme, or nil.
//   - bool: whether the key goes no further.
func (m *Model) settingsKey(key string) (tea.Cmd, bool) {
	if cmd, ok := m.view.settings.Key(key, ""); ok {
		return cmd, true
	}

	switch {
	case key == keymap.Esc, key == keymap.Settings:
		m.closeSettings()

		return nil, true
	case coverLeaves(key):
		m.closeSettings()

		return m.coverKey(key)
	default:
		return nil, !coverPasses(key)
	}
}

// closeCovers closes the Now playing and Settings views, as a layout without a main panel does,
// putting back a theme preview that was not kept.
func (m *Model) closeCovers() {
	m.view.nowPlaying.Close()
	m.closeSettings()
}

// nowPlayingKey handles a key press for the Now playing view. The view key opens the view, and
// while it shows, the view key and esc close it. Only the global and playback keys reach the
// model past the open view, so the hidden tab's list keys do nothing. The keys that open another
// view or the source menu close the view first and then reach the model.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the view took the key, so the model must not handle it.
func (m *Model) nowPlayingKey(key string) bool {
	now := m.view.nowPlaying
	if !now.Showing() {
		_, used := now.Key(key, "")

		return used
	}

	if _, used := now.Key(key, ""); used {
		return true
	}

	if coverLeaves(key) {
		now.Close()

		return false
	}

	return !coverPasses(key)
}

// applyTheme paints the TUI with a theme setting and an appearance at once, as the Settings view
// previews and keeps them.
//
// Parameters:
//   - name: the ui.theme value.
//   - mode: the ui.appearance value.
func (m *Model) applyTheme(name, mode string) {
	m.opts.Theme, m.opts.Appearance = name, mode
	m.repaint()
}

// background takes the terminal's background color, which the auto appearance follows, and
// repaints with it. The Settings view, while it shows, previews the auto appearance with it.
//
// Parameters:
//   - msg: the terminal's answer.
func (m *Model) background(msg *tea.BackgroundColorMsg) {
	m.detected = theme.Light
	if msg.IsDark() {
		m.detected = theme.Dark
	}

	if m.view.settings != nil {
		m.view.settings.Appearance().Detect(m.detected)
	}

	m.repaint()
}

// tabHidden reports whether a view shows in place of the open tab: the Search, the Now playing or
// the Settings view, or the first run. The tab strip and the sidebar then select no tab, and the
// keys that reach the model skip the hidden tab's view.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - bool: whether the open tab is hidden.
func tabHidden(vw *view) bool {
	return vw.search.Showing() || vw.nowPlaying.Showing() || vw.settings != nil || vw.dialogs.BeneathOpen()
}

// shownPart returns the part the main panel shows: the Search, the Now playing or the Settings
// view while it shows in the open tab's place, or else the open tab's part. The first run shows
// none.
//
// Returns:
//   - panelview.View: the part, or nil while the first run shows.
func (vw *view) shownPart() panelview.View { //nolint:ireturn // The parts are views of many types, held as View.
	switch {
	case vw.dialogs.BeneathOpen():
		return nil
	case vw.search.Showing():
		return vw.search
	case vw.nowPlaying.Showing():
		return vw.nowPlaying
	case vw.settings != nil:
		return vw.settings
	default:
		return vw.spec(vw.tab).part
	}
}

// coverLeaves reports whether a key opens a view that takes the place of the Now playing or the
// Settings view: a library view, the Search view, Settings, Now playing, or the source or sort
// menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key closes the view that covers the open tab.
func coverLeaves(key string) bool {
	switch key {
	case keymap.Search, keymap.Settings, keymap.NowPlaying, keymap.SourceMenu, keymap.SortMenu:
		return true
	default:
		return slices.ContainsFunc(panelview.AllTabs(), func(each panelview.TabNumber) bool {
			return each.Key() == key
		})
	}
}

// coverPasses reports whether a key reaches the model while the Now playing or the Settings view
// covers the open tab: the keymap board's global and playback keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the model handles the key.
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
