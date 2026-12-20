// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// State is the state of the help overlay, which lists the keys over whatever shows under it.
type State struct {
	// Open reports whether the overlay shows. While it does, it takes every key press.
	Open bool
}

// Bindings are the keys of the global table that the code binding them sets. The help then lists
// them as they are bound.
type Bindings struct {
	// Grid is the key that turns a list into a grid of covers and back.
	Grid string
	// Views are the keys that open the library views, from the lowest.
	Views []string
	// Seek is how far the arrow keys seek.
	Seek time.Duration
	// Jump is how far the shift+arrow keys seek.
	Jump time.Duration
}

// Keys and copy of the help overlay, from the help overlay board.
const (
	// closeKey closes the help overlay, as its footer says.
	closeKey = keymap.Esc
	// capsGap parts two keys an entry names that the board does not join with a slash or a space,
	// such as n and p.
	capsGap = "  "
	// overlayTitle is the title in the top border of the overlay.
	overlayTitle = "Keyboard shortcuts"
	// closeHint is the close hint at the right of the footer.
	closeHint = closeKey + " close"
	// viewsDash joins the lowest and highest view keys, as in "1–7".
	viewsDash = "–"
)

// Key handles a key press for the help overlay. The help key opens the overlay. While the
// overlay shows:
//   - the help key and esc close it.
//   - ctrl+c passes on so that it still quits.
//   - every other key does nothing.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the overlay took the key press, so it goes no further.
func (h *State) Key(key string) bool {
	if !h.Open {
		h.Open = key == keymap.Help

		return h.Open
	}

	switch key {
	case keymap.Help, closeKey:
		h.Open = false
	case keymap.Quit:
		return false
	default:
		// Every other key waits for the overlay to close.
	}

	return true
}

// Groups returns the keys the help overlay lists for every view, in the board's order. It is the
// one table of the global, playback and list keys. Each entry gives the key presses it stands
// for with the same constants the key handling matches where they exist. The view keys, the grid
// key and the seek step come from the code that binds them.
//
// Parameters:
//   - bound: the keys the code binding them sets. Views has at least one key.
//
// Returns:
//   - []keymap.Group: the groups, from the left of the overlay.
func Groups(bound *Bindings) []keymap.Group {
	return []keymap.Group{globalGroup(bound), playbackGroup(bound), listsGroup(bound)}
}

// globalGroup returns the GLOBAL group of the help overlay.
//
// Parameters:
//   - bound: the keys the code binding them sets. Views has at least one key.
//
// Returns:
//   - keymap.Group: the group.
func globalGroup(bound *Bindings) keymap.Group {
	lowest, highest := bound.Views[0], bound.Views[len(bound.Views)-1]

	return keymap.Group{Title: "GLOBAL", Entries: []keymap.Entry{
		{Caps: keymap.Help, Text: "this help", Keys: []string{keymap.Help}},
		{Caps: keymap.Search, Text: "search", Keys: []string{keymap.Search}},
		{Caps: keymap.Find, Text: "find in list", Keys: []string{keymap.Find}},
		{Caps: lowest + viewsDash + highest, Text: "library views", Keys: bound.Views},
		{Caps: keymap.NowPlaying, Text: "now playing", Keys: []string{keymap.NowPlaying}},
		{
			Caps: keymap.Settings + capsGap + keymap.Log, Text: "settings / log",
			Keys: []string{keymap.Settings, keymap.Log},
		},
		{Caps: keymap.NextFocus, Text: "next panel", Keys: []string{keymap.NextFocus}},
		{Caps: keymap.Close, Text: "close", Keys: []string{keymap.Close}},
		{Caps: keymap.QuitGofi, Text: "quit gofi", Keys: []string{keymap.QuitGofi, keymap.QuitGofiShift}},
		{Caps: keymap.Refresh, Text: "refresh source", Keys: []string{keymap.Refresh}},
		{Caps: keymap.SourceMenu, Text: "source menu", Keys: []string{keymap.SourceMenu}},
		{Caps: keymap.SortMenu, Text: "sort menu", Keys: []string{keymap.SortMenu}},
	}}
}

// playbackGroup returns the PLAYBACK group of the help overlay.
//
// Parameters:
//   - bound: the keys the code binding them sets.
//
// Returns:
//   - keymap.Group: the group.
func playbackGroup(bound *Bindings) keymap.Group {
	seek := "seek ±" + strconv.Itoa(int(bound.Seek/time.Second)) + " s"
	jump := "seek ±" + strconv.Itoa(int(bound.Jump/time.Second)) + " s"

	return keymap.Group{Title: "PLAYBACK", Entries: []keymap.Entry{
		{Caps: keymap.Space, Text: "play / pause", Keys: []string{keymap.Space}},
		{
			Caps: keymap.Next + capsGap + keymap.Prev, Text: "next / prev track",
			Keys: []string{keymap.Next, keymap.Prev},
		},
		{Caps: "← →", Text: seek, Keys: []string{keymap.Left, keymap.Right}},
		{Caps: "⇧← ⇧→", Text: jump, Keys: []string{keymap.JumpBack, keymap.JumpForward}},
		{Caps: "+ −", Text: "volume", Keys: []string{keymap.VolumeUp, keymap.VolumeUpPlain, keymap.VolumeDown}},
		{
			Caps: keymap.Shuffle + capsGap + keymap.Repeat, Text: "shuffle / repeat",
			Keys: []string{keymap.Shuffle, keymap.Repeat},
		},
		{Caps: keymap.Mute, Text: "mute", Keys: []string{keymap.Mute}},
		{Caps: keymap.ShowPlaying, Text: "show playing", Keys: []string{keymap.ShowPlaying}},
	}}
}

// listsGroup returns the LISTS group of the help overlay.
//
// Parameters:
//   - bound: the keys the code binding them sets.
//
// Returns:
//   - keymap.Group: the group.
func listsGroup(bound *Bindings) keymap.Group {
	return keymap.Group{Title: "LISTS", Entries: []keymap.Entry{
		{
			Caps: "↑↓ " + keymap.ListDown + " " + keymap.ListUp, Text: "move",
			Keys: []string{keymap.Up, keymap.Down, keymap.ListDown, keymap.ListUp},
		},
		{
			Caps: keymap.ListTop + " " + keymap.ListBottom, Text: "top / bottom",
			Keys: []string{keymap.ListTop, keymap.ListBottom},
		},
		{Caps: keymap.Enter, Text: "open / play", Keys: []string{keymap.Enter}},
		{Caps: keymap.Add, Text: "add to queue", Keys: []string{keymap.Add}},
		{Caps: keymap.AddAlbum, Text: "add album", Keys: []string{keymap.AddAlbum, keymap.AddAlbumShift}},
		{Caps: bound.Grid, Text: "list / grid", Keys: []string{bound.Grid}},
		{Caps: keymap.Esc, Text: "back", Keys: []string{keymap.Esc}},
		{
			Caps: keymap.PrevSource + " " + keymap.NextSource, Text: "change source",
			Keys: []string{keymap.PrevSource, keymap.NextSource},
		},
		{
			Caps: keymap.Favorite + " " + keymap.FavoritesOnly, Text: "favorite / only",
			Keys: []string{keymap.Favorite, keymap.FavoritesOnly},
		},
		{Caps: keymap.AddTo, Text: "add to playlist", Keys: []string{keymap.AddTo, keymap.AddToShift}},
		{Caps: "⇧F10", Text: "menu", Keys: []string{keymap.ContextMenu, keymap.ContextMenuKey}},
		{
			Caps: keymap.Select + " ⇧↑↓", Text: "select",
			Keys: []string{keymap.Select, keymap.SelectUp, keymap.SelectDown},
		},
	}}
}

// mouse returns the parts of the mouse line in the help overlay's footer, which the footer joins
// with separator and wraps between parts in a narrow box.
//
// Returns:
//   - []string: the parts, in order.
func mouse() []string {
	return []string{
		"Mouse: click selects", "double-click plays", "right-click opens a menu", "scroll", "click the bar to seek",
	}
}
