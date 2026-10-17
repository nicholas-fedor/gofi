// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// helpState is the state of the help overlay, which lists the keys over whatever shows under it.
type helpState struct {
	// open reports whether the overlay shows. While it does, it takes every key press.
	open bool
}

// helpGroup is one titled group of keys in the help overlay, such as GLOBAL.
type helpGroup struct {
	// title is the heading of the group.
	title string
	// entries are the keys of the group, one per row.
	entries []helpEntry
}

// helpEntry is one row of the help overlay: the keys as the help shows them, what they do, and
// the key presses they stand for.
type helpEntry struct {
	// caps are the keys as the help shows them, such as "n  p".
	caps string
	// text says what the keys do.
	text string
	// keys are the key presses the entry stands for, as [tea.Key.String] names them.
	keys []string
}

// Keys and copy of the help overlay, from the help overlay board.
const (
	// helpCloseKey closes the help overlay, as its footer says.
	helpCloseKey = keymap.Esc
	// helpTitle is the title in the top border of the overlay.
	helpTitle = "Keyboard shortcuts"
	// helpClose is the close hint at the right of the footer.
	helpClose = helpCloseKey + " close"
	// viewsDash joins the lowest and highest tab keys, as in 1–7.
	viewsDash = "–"
)

// key handles a key press for the help overlay. The help key opens the overlay. While the
// overlay shows, the help key and esc close it, ctrl+c passes on so that it still quits, and
// every other key does nothing.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the overlay took the key press, so it goes no further.
func (h *helpState) key(key string) bool {
	if !h.open {
		h.open = key == keymap.Help

		return h.open
	}

	switch key {
	case keymap.Help, helpCloseKey:
		h.open = false
	case keymap.Quit:
		return false
	default:
		// Every other key waits for the overlay to close.
	}

	return true
}

// helpGroups returns the keys the help overlay lists, in the board's order. It is the one table
// of key descriptions. Each entry names the key presses it stands for with the same constants
// the key handling matches where they exist, and the tab keys and the seek step come from the
// code that binds them.
//
// Returns:
//   - []helpGroup: the groups, from the left of the overlay.
func helpGroups() []helpGroup {
	views := tabs()
	viewKeys := make([]string, 0, len(views))

	for _, each := range views {
		viewKeys = append(viewKeys, each.key())
	}

	lowest, highest := slices.Min(views), slices.Max(views)

	seek := "seek ±" + strconv.Itoa(int(seekStep/time.Second)) + " s"

	return []helpGroup{
		{title: "GLOBAL", entries: []helpEntry{
			{caps: keymap.Help, text: "this help", keys: []string{keymap.Help}},
			{caps: keymap.Search, text: "search", keys: []string{keymap.Search}},
			{caps: lowest.key() + viewsDash + highest.key(), text: "library views", keys: viewKeys},
			{caps: keymap.NextFocus, text: "next panel", keys: []string{keymap.NextFocus}},
			{caps: "q", text: "quit", keys: []string{"q"}},
			{caps: keymap.Refresh, text: "refresh source", keys: []string{keymap.Refresh}},
			{caps: keymap.SourceMenu, text: "source menu", keys: []string{keymap.SourceMenu}},
			{caps: keymap.SortMenu, text: "sort menu", keys: []string{keymap.SortMenu}},
		}},
		{title: "PLAYBACK", entries: []helpEntry{
			{caps: keymap.Space, text: "play / pause", keys: []string{keymap.Space}},
			{caps: "n  p", text: "next / prev track", keys: []string{"n", "p"}},
			{caps: "← →", text: seek, keys: []string{keymap.Left, keymap.Right}},
			{caps: "+ −", text: "volume", keys: []string{"+", "=", "-"}},
			{caps: "s  r", text: "shuffle / repeat", keys: []string{"s", "r"}},
			{caps: "m", text: "mute", keys: []string{"m"}},
		}},
		{title: "LISTS", entries: []helpEntry{
			{caps: "↑↓ j k", text: "move", keys: []string{keymap.Up, keymap.Down, "j", "k"}},
			{caps: keymap.Enter, text: "open / play", keys: []string{keymap.Enter}},
			{caps: keymap.Add, text: "add to queue", keys: []string{keymap.Add}},
			{caps: keymap.AddAlbum, text: "add album", keys: []string{keymap.AddAlbum, keymap.AddAlbumShift}},
			{caps: viewToggleKey, text: "list / grid", keys: []string{viewToggleKey}},
			{caps: keymap.Esc, text: "back", keys: []string{keymap.Esc}},
			{caps: "[ ]", text: "change source", keys: []string{"[", "]"}},
			{caps: keymap.Favorite, text: "favorite", keys: []string{keymap.Favorite}},
			{caps: keymap.AddTo, text: "add to playlist", keys: []string{keymap.AddTo, keymap.AddToShift}},
		}},
	}
}

// viewHelp returns the group of keys named after the open view, for a view with keys of its own
// that the help names: SOURCES on the Sources view. The Settings, Now playing and Search views
// cover the view under them, so they show none.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []helpGroup: the group, or none.
func viewHelp(vw *view) []helpGroup {
	if vw.tab != tabSources || vw.settings != nil || vw.nowPlaying.open || vw.searching {
		return nil
	}

	return []helpGroup{{title: "SOURCES", entries: []helpEntry{
		{caps: addSourceKey, text: "add", keys: []string{addSourceKey}},
		{caps: editSourceKey, text: "edit", keys: []string{editSourceKey}},
		{caps: testSourceKey, text: "test", keys: []string{testSourceKey}},
		{caps: inSearchKey, text: "in search", keys: []string{inSearchKey}},
		{caps: removeSourceKey, text: "remove", keys: []string{removeSourceKey}},
	}}}
}

// helpMouse returns the parts of the mouse line in the help overlay's footer, which the footer
// joins with separator and wraps between parts in a narrow box.
//
// Returns:
//   - []string: the parts, in order.
func helpMouse() []string {
	return []string{"Mouse: click selects", "double-click plays", "scroll", "click the bar to seek"}
}
