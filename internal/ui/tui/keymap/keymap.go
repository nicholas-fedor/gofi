// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keymap

// Keys that move around and act in every view.
const (
	// Enter plays or opens what the cursor is on, in every list.
	Enter = "enter"
	// Esc goes back, or closes what is open.
	Esc = "esc"
	// Quit quits from anywhere, even while a menu, a dialog or an overlay takes the other
	// keys.
	Quit = "ctrl+c"
	// Close closes the TUI as the ui.q setting says: gofi keeps playing in the background, or
	// it quits.
	Close = "q"
	// QuitGofi quits gofi and stops the music, wherever the global keys reach.
	QuitGofi = "Q"
	// QuitGofiShift is QuitGofi as a terminal that reports the shift key names it.
	QuitGofiShift = "shift+q"
	// Space plays and pauses.
	Space = "space"
	// Toggle checks or unchecks the choice under the cursor, such as a station to import.
	Toggle = Space
	// Up moves a list cursor up.
	Up = "up"
	// Down moves a list cursor down.
	Down = "down"
	// Left seeks back. Where a view lays its rows out across, it moves left, such as in the
	// Artists view's columns and the Albums grid's cards.
	Left = "left"
	// Right seeks forward, or moves right where a view lays its rows out across.
	Right = "right"
	// NextFocus moves the focus to the next panel of the full layout. It moves the Search view's
	// focus from the input to the results, and a dialog's focus to its next control.
	NextFocus = "tab"
	// PrevFocus moves the focus to the control before, as up does.
	PrevFocus = "shift+tab"
)

// Keys of the players and the queue, from the keymap board. A terminal that reports the shift
// key names a shifted letter as shift and the letter, such as shift+j. So each shifted key has
// both names.
const (
	// Shuffle turns shuffle on and off, from the players' shuffle control too.
	Shuffle = "s"
	// Repeat moves to the next repeat mode, from the players' and the Queue view's repeat
	// controls too.
	Repeat = "r"
	// Add adds what the cursor is on to the queue, such as an album, an artist's tracks or a
	// track.
	Add = "a"
	// AddAlbum adds the album the cursor is in to the queue, or every album of the artist
	// the cursor is on.
	AddAlbum = "A"
	// AddAlbumShift is AddAlbum as a terminal reports it without its text.
	AddAlbumShift = "shift+a"
	// AddTo opens the Add to playlist menu.
	AddTo = "P"
	// AddToShift is AddTo as a terminal reports it without its text.
	AddToShift = "shift+p"
	// MoveUp moves the entry under the cursor one place up, in the queue and in a playlist.
	MoveUp = "K"
	// MoveUpShift is MoveUp as a terminal that reports the shift key names it.
	MoveUpShift = "shift+k"
	// MoveDown moves the entry under the cursor one place down, in the queue and in a
	// playlist.
	MoveDown = "J"
	// MoveDownShift is MoveDown as a terminal that reports the shift key names it.
	MoveDownShift = "shift+j"
)

// Keys that open menus, views and overlays from the views of the compact and full layouts, as
// the keymap and help overlay boards bind them.
const (
	// Favorite marks or unmarks the row under the cursor, or what plays in the Now playing view.
	Favorite = "*"
	// Help opens the help overlay, and closes it while it shows.
	Help = "?"
	// Search opens the Search view from any view of the compact and full layouts. In the
	// results it moves focus back to the input.
	Search = "/"
	// Find opens the Search view as a find in the open list: scoped to the source the list shows
	// and the kind of match the list shows.
	Find = "f"
	// SourceMenu opens and closes the source menu. It pairs with Refresh, which refreshes
	// the source.
	SourceMenu = "ctrl+s"
	// SortMenu opens and closes the sort menu. It sits beside SourceMenu, which opens the
	// source menu.
	SortMenu = "ctrl+o"
	// Refresh refreshes the active source from any tab. While the Playlists view shows, it
	// refreshes that view's source, which also loads a failed listing again.
	Refresh = "ctrl+r"
)

// Keys of the confirm dialogs, such as the dialog that asks before a source is removed.
const (
	// Confirm does what the dialog asks about.
	Confirm = "y"
	// Cancel closes the dialog, as esc does.
	Cancel = "n"
)

// Keys the text inputs of the dialogs take.
const (
	// Backspace deletes the character before the cursor.
	Backspace = "backspace"
	// Delete deletes the character under the cursor.
	Delete = "delete"
	// Home moves the cursor to the start, as ctrl+a does.
	Home = "home"
	// End moves the cursor to the end, as ctrl+e does.
	End = "end"
	// ClearLine deletes everything before the cursor.
	ClearLine = "ctrl+u"
)
