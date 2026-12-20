// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keymap

// Group is one titled group of keys in the help overlay, such as GLOBAL.
type Group struct {
	// Title is the heading of the group.
	Title string
	// Entries are the keys of the group, one per row.
	Entries []Entry
}

// Entry is one row of the help overlay: the keys as the help shows them, what they do, and the
// key presses they stand for.
type Entry struct {
	// Caps are the keys as the help shows them, such as "n  p".
	Caps string
	// Text says what the keys do.
	Text string
	// Keys are the key presses the entry stands for, as bubbletea's Key.String names them.
	Keys []string
}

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
	// it quits. A menu that runs as a command of its own, such as gofi radio browse, quits on it.
	Close = "q"
	// QuitGofi quits gofi and stops the music, wherever the global keys work.
	QuitGofi = "Q"
	// QuitGofiShift is QuitGofi as a terminal that reports the shift key names it.
	QuitGofiShift = "shift+q"
	// Space plays and pauses.
	Space = "space"
	// Toggle checks or unchecks the choice under the cursor, such as a station to import.
	Toggle = Space
	// ToggleAll checks every choice of the Import dialog not added yet, or unchecks them all once
	// they are.
	ToggleAll = "a"
	// Up moves a list cursor up.
	Up = "up"
	// Down moves a list cursor down.
	Down = "down"
	// Left seeks back. Where a view lays its rows out across, it moves left, such as in the
	// Artists view's columns and the Albums grid's cards.
	Left = "left"
	// Right seeks forward, or moves right where a view lays its rows out across.
	Right = "right"
	// SeeAll scopes a search of every source to the source of the group under the cursor, as the
	// group's see all › offers. The arrow points the way the › does.
	SeeAll = Right
	// AllSources scopes a search of one source back to every source in search.
	AllSources = Left
	// NextFocus moves the focus to the next panel of the full layout. It moves the Search view's
	// focus from the input to the results, and a dialog's focus to its next control.
	NextFocus = "tab"
	// PrevFocus moves the focus to the control before, as up does.
	PrevFocus = "shift+tab"
)

// Keys of the players and the queue, from the keymap board. Each shifted key has both names,
// since a terminal that reports the shift key reports a shifted letter as shift and the letter,
// such as shift+j.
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
	// Clear removes every queue entry but the current one.
	Clear = "c"
	// ShuffleQueue shuffles the queue's entries up next once.
	ShuffleQueue = "S"
	// ShuffleQueueShift is ShuffleQueue as a terminal that reports the shift key names it.
	ShuffleQueueShift = "shift+s"
)

// Keys of the players, from the keymap board, beside Space, Shuffle and Repeat.
const (
	// Next plays the next track.
	Next = "n"
	// Prev plays the previous track.
	Prev = "p"
	// Mute mutes and unmutes.
	Mute = "m"
	// VolumeUp turns the volume up.
	VolumeUp = "+"
	// VolumeUpPlain turns the volume up from the key that holds + without the shift key it needs.
	VolumeUpPlain = "="
	// VolumeDown turns the volume down.
	VolumeDown = "-"
	// JumpBack seeks back further than Left does.
	JumpBack = "shift+left"
	// JumpForward seeks forward further than Right does.
	JumpForward = "shift+right"
)

// Keys that move a list's cursor beside the arrow keys, as vi moves, and that change the source a
// list shows.
const (
	// ListDown moves a list cursor down, as Down does.
	ListDown = "j"
	// ListUp moves a list cursor up, as Up does.
	ListUp = "k"
	// ListLeft moves left where a view lays its rows out across, as Left does.
	ListLeft = "h"
	// ListRight moves right where a view lays its rows out across, as Right does.
	ListRight = "l"
	// ListTop moves a list cursor to the first row, as Home does.
	ListTop = "g"
	// ListBottom moves a list cursor to the last row, as End does.
	ListBottom = "G"
	// PageUp moves a list cursor up a page.
	PageUp = "pgup"
	// PageDown moves a list cursor down a page.
	PageDown = "pgdown"
	// PrevSource shows the source before the active one.
	PrevSource = "["
	// NextSource shows the source after the active one.
	NextSource = "]"
)

// Keys that pick rows of a list, as a desktop list selects them.
const (
	// Select picks the row under the cursor, or drops it while it is picked.
	Select = "t"
	// SelectUp moves the cursor up and picks the rows from the anchor to it.
	SelectUp = "shift+up"
	// SelectDown moves the cursor down and picks the rows from the anchor to it.
	SelectDown = "shift+down"
)

// Keys that open menus, views and overlays from the views of the compact and full layouts, as
// the keymap and help overlay boards bind them.
const (
	// Favorite marks or unmarks the row under the cursor, or what plays in the Now playing view.
	Favorite = "*"
	// Help opens the help overlay, and closes it while it shows.
	Help = "?"
	// ContextMenu opens the context menu of the row under the cursor, as a right click on the row
	// does, or the view's own menu where the cursor is on no row.
	ContextMenu = "shift+f10"
	// ContextMenuKey is the keyboard's Menu key, which does what ContextMenu does where the
	// terminal reports it.
	ContextMenuKey = "menu"
	// Search opens the Search view from any view of the compact and full layouts. In the
	// results it moves focus back to the input.
	Search = "/"
	// Find opens the Search view as a find in the open list: scoped to the source the list shows
	// and the kind of match the list shows.
	Find = "f"
	// FavoritesOnly turns the favorites toggle of the Albums and Tracks views on or off.
	FavoritesOnly = "F"
	// SourceMenu opens and closes the open view's source menu.
	SourceMenu = "ctrl+s"
	// SortMenu opens and closes the open view's sort menu.
	SortMenu = "ctrl+o"
	// Refresh refreshes the active source from any tab. While the Playlists view shows, it
	// refreshes that view's source, which also loads a failed listing again.
	Refresh = "ctrl+r"
	// NowPlaying opens and closes the Now playing view.
	NowPlaying = "o"
	// ShowPlaying opens the album of the track that plays with the cursor on the track, or the
	// Queue view where the track has no album the TUI lists.
	ShowPlaying = "."
	// Settings opens the Settings view, and closes it while it shows.
	Settings = ","
	// Log opens Settings on its Log section, on the entry of the newest toast that reports a
	// failure.
	Log = "L"
	// ViewToggle switches the Albums view or the Playlists view between the list and the grid.
	ViewToggle = "v"
	// Filter opens the first filter's picker in Browse, which finds stations in
	// radio-browser.info. Left and right move to the others. It is the find key, which Browse
	// binds to its filters.
	Filter = Find
	// Browse opens Browse from the Radio view.
	Browse = "b"
)

// Keys of the views whose rows the user keeps, such as the sources, the stations, gofi's own
// playlists and the themes, from the keymap board. A view shadows a player key of the same name,
// such as Next, while it shows.
const (
	// New opens the dialog that adds a row: a source, a station, a playlist or a theme copied
	// from the one under the cursor.
	New = "n"
	// Edit opens the edit dialog of the row under the cursor: a source, a station, a playlist's
	// name or a theme.
	Edit = "e"
	// Remove removes the row under the cursor: a queue entry, a playlist's entry or a favorite. It
	// asks first for a source or one of gofi's own playlists.
	Remove = "x"
	// DeletePlaylist deletes the playlist the detail shows, asking first.
	DeletePlaylist = "X"
	// DeletePlaylistShift is DeletePlaylist as a terminal reports it without its text.
	DeletePlaylistShift = "shift+x"
	// Import opens the import dialog of the stations on the Radio view, or of the themes on the
	// Settings view.
	Import = "i"
	// InSearch puts the focused source in search, or leaves it out, on the Sources view.
	InSearch = "i"
	// Test tests the focused source on the Sources view.
	Test = "t"
)

// Keys of the dialogs, such as the dialog that asks before a source is removed.
const (
	// Confirm does the action the dialog is about.
	Confirm = "y"
	// Cancel closes the dialog, as esc does.
	Cancel = "n"
	// Save saves the theme in the theme editor from any control. It is the source menu's key,
	// which the editor shadows while it takes every key.
	Save = SourceMenu
)

// Keys the text inputs of the dialogs take.
const (
	// Backspace deletes the character before the cursor.
	Backspace = "backspace"
	// Delete deletes the character under the cursor.
	Delete = "delete"
	// Home moves the cursor to the start, as StartOfLine does. In a list it moves the cursor to
	// the first row.
	Home = "home"
	// End moves the cursor to the end, as EndOfLine does. In a list it moves the cursor to the
	// last row.
	End = "end"
	// StartOfLine moves the cursor to the start.
	StartOfLine = "ctrl+a"
	// EndOfLine moves the cursor to the end.
	EndOfLine = "ctrl+e"
	// ClearLine deletes everything before the cursor.
	ClearLine = "ctrl+u"
)

// EditEntries returns the help entries of the keys that edit a list in its own order, such as the
// queue or one of the user's playlists: move, then remove.
//
// Returns:
//   - []Entry: the entries.
func EditEntries() []Entry {
	return []Entry{
		{Caps: MoveUp + " " + MoveDown, Text: "move", Keys: []string{MoveUp, MoveDown, MoveUpShift, MoveDownShift}},
		{Caps: Remove, Text: "remove", Keys: []string{Remove}},
	}
}
