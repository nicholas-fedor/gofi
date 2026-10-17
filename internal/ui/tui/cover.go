// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
)

// settingsOpenKey opens the Settings view, and closes it while it shows.
const settingsOpenKey = ","

// coverKey hands a key press to what covers the open tab of the compact and full layouts, before
// the open view and the global keys see it. Esc clears the toasts while any show. The Settings
// and Now playing views take their own keys and drop the keys of the tab they hide, and the keys
// that open another view close them first. The settings key opens the Settings view in place of
// the Now playing view, and the Now playing key opens that view. The source and sort menus and
// the Sources view's remove dialog, when open, and the mini layout take the key instead.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key goes no further.
func (m *Model) coverKey(key string) (tea.Cmd, bool) {
	if m.view.menuOpen() || m.view.sources.removing != "" || !layout.Browses(layout.For(m.width, m.height)) {
		return nil, false
	}

	if m.view.toasts.Key(key) {
		return nil, true
	}

	if m.view.settings != nil {
		return m.settingsKey(key)
	}

	if key == settingsOpenKey {
		m.view.nowPlaying.Open = false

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
	if !m.view.nowPlaying.Open {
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
// with no preview to put back and the settings key close it. The keys that open another view
// close it too, putting back a preview that was not kept, and then open that view. The global
// and playback keys reach the model, and every other key does nothing.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the write of a kept theme, or nil.
//   - bool: whether the key goes no further.
func (m *Model) settingsKey(key string) (tea.Cmd, bool) {
	if cmd, ok := m.view.settings.key(key); ok {
		return cmd, true
	}

	switch {
	case key == keymap.Esc, key == settingsOpenKey:
		m.closeSettings()

		return nil, true
	case coverLeaves(key):
		m.closeSettings()

		return m.coverKey(key)
	default:
		return nil, !coverPasses(key)
	}
}

// openSettings opens the Settings view on the theme settings in use, with its theme list fitted
// to the main panel, and reads the settings its other sections show. A model without a settings
// store keeps what is picked there for the session only.
//
// Returns:
//   - tea.Cmd: the read of the settings, or nil without a store.
func (m *Model) openSettings() tea.Cmd {
	var (
		store  settingSetter
		lister settingLister
		links  linkReader
	)

	if m.opts.Settings != nil {
		store, lister = m.opts.Settings, m.opts.Settings
	}

	if m.opts.Hooks.Scrobble != nil {
		links = m.opts.Hooks.Scrobble
	}

	m.view.settings = newSettingsState(&settingsDeps{
		store: store, lister: lister, apply: m.applyTheme, run: m.run,
		live: settingsLive{
			sources: m.view.sources, scrobble: &m.view.scrobble, links: links, probe: m.opts.Hooks.Desktop,
			output: m.view.nowPlaying.Output, dirs: m.opts.Hooks.Dirs, logLevel: m.opts.Log.GetLevel().String(),
		},
		kept: themePick{name: m.opts.Theme, mode: m.opts.Appearance}, themes: m.opts.Themes, detected: m.detected,
	})
	m.view.settings.resize(panelHeight(m.height))

	return m.view.settings.load()
}

// closeSettings closes the Settings view, putting back the theme it previews when the preview
// was not kept.
func (m *Model) closeSettings() {
	if m.view.settings == nil {
		return
	}

	m.view.settings.revert()

	m.view.settings = nil
}

// closeCovers closes the Now playing and Settings views, as a layout without a main panel does,
// putting back a theme preview that was not kept.
func (m *Model) closeCovers() {
	m.view.nowPlaying.Open = false
	m.closeSettings()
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
		m.view.settings.detect(m.detected)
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
	return vw.searching || vw.nowPlaying.Open || vw.settings != nil || vw.welcome != nil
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
	case keymap.Search, settingsOpenKey, nowplaying.ViewKey, keymap.SourceMenu, keymap.SortMenu:
		return true
	default:
		return slices.ContainsFunc(tabs(), func(each tab) bool { return each.key() == key })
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
	case keymap.Space, "n", "p", keymap.Left, keymap.Right, "shift+left", "shift+right", "+", "=", "-", "m", "s", "r":
		return true
	case keymap.Help, "q", keymap.Quit, keymap.Refresh, keymap.NextFocus, "shift+tab":
		return true
	default:
		return false
	}
}
