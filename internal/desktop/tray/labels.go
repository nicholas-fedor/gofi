// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// action is what a menu item does when chosen.
type action int

// toggle is how a menu item shows a state.
type toggle int

// menuItem is one item of the tray menu, from the tray menu boards.
type menuItem struct {
	// label is the item's text, or "" for a separator.
	label string
	// children are the items of a submenu.
	children []menuItem
	// act is what choosing the item does.
	act action
	// toggle is how the item shows checked.
	toggle toggle
	// id names the item in the menu.
	id int32
	// enabled reports whether the item can be chosen.
	enabled bool
	// checked reports whether a check or radio item is on.
	checked bool
	// separator reports whether the item is a separator.
	separator bool
}

// What choosing a menu item does.
const (
	// actNone does nothing, as the header does.
	actNone action = iota
	// actToggle plays or pauses.
	actToggle
	// actPrev restarts the track or goes back one.
	actPrev
	// actNext skips to the next track.
	actNext
	// actShuffle turns shuffle on or off.
	actShuffle
	// actRepeatOff turns repeat off.
	actRepeatOff
	// actRepeatAll repeats the queue.
	actRepeatAll
	// actRepeatOne repeats the track.
	actRepeatOne
	// actOpen opens the TUI.
	actOpen
	// actQuit quits gofi serve.
	actQuit
)

// How a menu item shows a state.
const (
	// toggleNone shows none.
	toggleNone toggle = iota
	// toggleCheck shows a check box.
	toggleCheck
	// toggleRadio shows a radio button.
	toggleRadio
)

// menuSize is how many items the menu has at most.
const menuSize = 12

// The ids of the menu items, which stay the same as the menu changes.
const (
	idTitle int32 = iota + 1
	idArtist
	idSeparatorPlay
	idToggle
	idPrev
	idNext
	idSeparatorModes
	idShuffle
	idRepeat
	idRepeatOff
	idRepeatAll
	idRepeatOne
	idSeparatorApp
	idOpen
	idQuit
)

// Copy of the tray menu and tooltip, from their boards.
const (
	// appCopy is the tooltip's title.
	appCopy = build.Name
	// nothingCopy stands in for what plays while nothing does.
	nothingCopy = "Nothing playing"
	// pausedCopy starts the tooltip's first line while paused.
	pausedCopy = "Paused · "
	// separatorCopy joins the artist and the album.
	separatorCopy = " · "
)

// menuOf returns the tray menu for a snapshot: a header of what plays, the playback controls,
// shuffle and the repeat submenu, then Open gofi and Quit gofi. With nothing queued, the header
// says so and the playback controls are off.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - []menuItem: the items, top down.
func menuOf(st *playback.State) []menuItem {
	item, playing := st.NowPlaying()

	items := make([]menuItem, 0, menuSize)

	switch {
	case !playing:
		items = append(items, label(idTitle, nothingCopy))
	case item.Artist == "":
		items = append(items, label(idTitle, item.Title))
	default:
		items = append(items, label(idTitle, item.Title), label(idArtist, item.Artist))
	}

	play := "Play"
	if st.Status == playback.StatusPlaying {
		play = "Pause"
	}

	repeat := command(idRepeat, "Repeat", actNone, true)

	repeat.children = []menuItem{
		radio(idRepeatOff, "Off", actRepeatOff, st.Repeat == queue.RepeatOff),
		radio(idRepeatAll, "All", actRepeatAll, st.Repeat == queue.RepeatAll),
		radio(idRepeatOne, "One", actRepeatOne, st.Repeat == queue.RepeatOne),
	}

	shuffle := command(idShuffle, "Shuffle", actShuffle, true)

	shuffle.toggle, shuffle.checked = toggleCheck, st.Shuffle

	return append(items,
		separator(idSeparatorPlay),
		command(idToggle, play, actToggle, playing),
		command(idPrev, "Previous", actPrev, playing),
		command(idNext, "Next", actNext, playing),
		separator(idSeparatorModes),
		shuffle,
		repeat,
		separator(idSeparatorApp),
		command(idOpen, "Open gofi", actOpen, true),
		command(idQuit, "Quit gofi", actQuit, true),
	)
}

// tooltipOf returns the tooltip's text for a snapshot. The first line is what plays, after
// Paused while paused. The second is the artist and the album.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - string: the tooltip's text, its lines joined with line breaks.
func tooltipOf(st *playback.State) string {
	item, playing := st.NowPlaying()
	if !playing {
		return nothingCopy
	}

	first := item.Title
	if st.Status == playback.StatusPaused {
		first = pausedCopy + first
	}

	second := strings.Join(nonEmpty(item.Artist, item.Album), separatorCopy)
	if second == "" {
		return first
	}

	return first + "\n" + second
}

// command returns an item that does act.
//
// Parameters:
//   - id: the item's id.
//   - text: the item's label.
//   - act: what choosing it does.
//   - enabled: whether it can be chosen.
//
// Returns:
//   - menuItem: the item.
func command(id int32, text string, act action, enabled bool) menuItem {
	return menuItem{
		label: text, children: nil, id: id, act: act, toggle: toggleNone, enabled: enabled, checked: false,
		separator: false,
	}
}

// label returns an item that shows text and cannot be chosen, as the header does.
//
// Parameters:
//   - id: the item's id.
//   - text: the text.
//
// Returns:
//   - menuItem: the item.
func label(id int32, text string) menuItem {
	return command(id, text, actNone, false)
}

// nonEmpty returns the texts that are not empty, in order.
//
// Parameters:
//   - texts: the texts.
//
// Returns:
//   - []string: the texts with something in them.
func nonEmpty(texts ...string) []string {
	kept := make([]string, 0, len(texts))

	for _, text := range texts {
		if text != "" {
			kept = append(kept, text)
		}
	}

	return kept
}

// radio returns an item of the repeat submenu.
//
// Parameters:
//   - id: the item's id.
//   - text: the item's label.
//   - act: what choosing it does.
//   - on: whether it is the mode in force.
//
// Returns:
//   - menuItem: the item.
func radio(id int32, text string, act action, on bool) menuItem {
	item := command(id, text, act, true)

	item.toggle, item.checked = toggleRadio, on

	return item
}

// separator returns a separator.
//
// Parameters:
//   - id: the separator's id.
//
// Returns:
//   - menuItem: the separator.
func separator(id int32) menuItem {
	item := command(id, "", actNone, true)

	item.separator = true

	return item
}
