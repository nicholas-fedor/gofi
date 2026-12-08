// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Labels of what gofi plays, from the 120x36 Now playing board. Other views use the same labels,
// such as a playlist's Source column and the Settings view's Playback section.
const (
	// GainLabel names the ReplayGain applied to a track.
	GainLabel = "ReplayGain"
	// SourceLabel names the source a track plays from.
	SourceLabel = "Source"
	// OutputLabel names the audio output.
	OutputLabel = "Output"
	// FormatLabel names a track's format, which the theme import's preview shows too.
	FormatLabel = "Format"
)

// Names the first run, the Settings view and the breadcrumb give the same thing.
const (
	// LibraryLabel names the sidebar, in its border, and the empty panel the first run shows over.
	LibraryLabel = "Library"
	// SettingsLabel names the Settings view, in its panel's border, the breadcrumb and the
	// sidebar's last row.
	SettingsLabel = "Settings"
	// AddSourceLabel adds a source, as the sidebar's row, the add source menu's title and the
	// source dialogs' button.
	AddSourceLabel = "Add source"
	// FoldersLabel heads the music folders, in the first run and in the Settings view's Library
	// section.
	FoldersLabel = "Music folders"
	// FirstRunLabel names the first run, in the breadcrumb and in the Settings view's Advanced
	// section.
	FirstRunLabel = "Welcome"
)

// FavoritesOnly is the sort menu's entry, and the sort picker's name, for a listing of the
// source's favorites alone, which the Albums and the Tracks panels offer.
const FavoritesOnly = "Favorites only"

// StationKept is the title of the toast that tells of a station Browse found whose name a station
// the user keeps has already, which an add of it and a favorite of it both show. No board shows
// it.
const StationKept = "Already in stations"

// AppearanceCopy labels the Auto, Dark and Light choice of the Settings view, the first run and
// the theme editor.
const AppearanceCopy = "Appearance"

// Buttons a source's card and its dialogs share, from the flow boards.
const (
	// SignInCopy is the button that signs in to a source again.
	SignInCopy = "Sign in"
	// TestCopy is the button that tests a login.
	TestCopy = "Test"
)

// Entries of the context menus, from the context menu board.
const (
	// OpenLabel opens what the menu acts on, such as an album's detail.
	OpenLabel = "Open"
	// PlayLabel plays what the menu acts on.
	PlayLabel = "Play"
	// ShuffleLabel plays it with shuffle turned on.
	ShuffleLabel = "Shuffle"
	// EditLabel opens the dialog that edits it.
	EditLabel = "Edit…"
	// AddToStationsLabel adds a station the directory lists to the user's stations.
	AddToStationsLabel = "Add to stations"
	// SignInLabel opens the dialog that signs in to a source again.
	SignInLabel = "Sign in…"
	// RemoveAskLabel asks before a source is removed.
	RemoveAskLabel = "Remove…"
	// IncludeInSearchLabel makes a search of every source include the source.
	IncludeInSearchLabel = "Include in search"
	// LeaveOutOfSearchLabel makes a search of every source pass the source over.
	LeaveOutOfSearchLabel = "Leave out of search"
	// UseThemeLabel keeps a theme as the one gofi draws with.
	UseThemeLabel = "Use theme"
	// NewFromThemeLabel opens the theme editor with a copy of a theme.
	NewFromThemeLabel = "New from this…"
	// ExportLabel exports a theme as a file.
	ExportLabel = "Export…"
	// ShowGridLabel shows a list's items as a grid of covers.
	ShowGridLabel = "Show as grid"
	// ShowListLabel shows a list's items as rows.
	ShowListLabel = "Show as list"
	// SortLabel opens the sort menu of a list.
	SortLabel = "Sort…"
	// SourceMenuLabel opens the source menu of a list.
	SourceMenuLabel = "Source…"
	// FindLabel opens a find in the open list.
	FindLabel = "Find…"
	// RefreshLabel asks the source for its list again.
	RefreshLabel = "Refresh"
	// RepeatLabel cycles the repeat mode, followed by the mode it switches to.
	RepeatLabel = "Repeat"
	// ClearLabel removes every queue entry but the current one.
	ClearLabel = "Clear"
	// NewPlaylistLabel opens the dialog that takes a new playlist's name.
	NewPlaylistLabel = "New playlist…"
	// AddStationLabel opens the Add station dialog.
	AddStationLabel = "Add station…"
	// ImportStationsLabel opens the Import M3U/PLS dialog.
	ImportStationsLabel = "Import M3U/PLS…"
	// BrowseLabel opens the station finder.
	BrowseLabel = "Browse"
	// RenameLabel opens the dialog that renames it.
	RenameLabel = "Rename…"
	// DeleteLabel opens the dialog that asks before it is deleted.
	DeleteLabel = "Delete…"
	// PlayNextLabel adds a track to play right after what plays.
	PlayNextLabel = "Play next"
	// AddToQueueLabel adds it to the queue.
	AddToQueueLabel = "Add to queue"
	// AddAlbumLabel adds a track's whole album to the queue.
	AddAlbumLabel = "Add album"
	// AddPlaylistLabel adds a track's whole playlist to the queue.
	AddPlaylistLabel = "Add playlist"
	// MoveUpLabel moves an entry of a playlist or the queue one place up.
	MoveUpLabel = "Move up"
	// MoveDownLabel moves an entry of a playlist or the queue one place down.
	MoveDownLabel = "Move down"
	// RemoveLabel removes an entry from a playlist or the queue.
	RemoveLabel = "Remove"
	// AddToPlaylistLabel opens the Add to playlist menu for it.
	AddToPlaylistLabel = "Add to playlist…"
	// FavoriteLabel marks it as a favorite.
	FavoriteLabel = "Favorite"
	// UnfavoriteLabel unmarks a favorite.
	UnfavoriteLabel = "Unfavorite"
	// CopyLabel copies what a row names, such as a track's artist and title.
	CopyLabel = "Copy"
	// DetailsLabel opens the details of a track.
	DetailsLabel = "Details…"
	// CopyAddressLabel copies a station's stream address or a server's address.
	CopyAddressLabel = "Copy address"
	// PauseLabel pauses what plays.
	PauseLabel = "Pause"
	// StopLabel stops what plays and keeps the queue.
	StopLabel = "Stop"
	// SleepTimerLabel opens the sleep timer's choices.
	SleepTimerLabel = "Sleep timer…"
	// SleepTimerTitle names the sleep timer's choices.
	SleepTimerTitle = "Sleep timer"
	// TrackEndLabel sets the sleep timer for the end of the track.
	TrackEndLabel = "End of track"
	// SleepOffLabel turns the sleep timer off.
	SleepOffLabel = "Off"
	// NextLabel skips to the next entry of the queue.
	NextLabel = "Next"
	// PreviousLabel goes back to the previous entry of the queue.
	PreviousLabel = "Previous"
	// OpenNowPlayingLabel opens the Now playing view.
	OpenNowPlayingLabel = "Open Now playing"
	// OpenQueueLabel opens the Queue view.
	OpenQueueLabel = "Open Queue"
	// GoToAlbumLabel opens a track's album.
	GoToAlbumLabel = "Go to album"
	// GoToArtistLabel opens an artist's albums.
	GoToArtistLabel = "Go to artist"
)

// Entries of the sort menu that browse a source's albums by genre or decade, and the first entry
// of each menu they open, from the Albums sort menu boards.
const (
	// GenreMenuLabel opens the menu of the source's genres.
	GenreMenuLabel = "Genre…"
	// DecadeMenuLabel opens the menu of the decades the source's albums come from.
	DecadeMenuLabel = "Decade…"
	// AnyGenreLabel lists the albums of every genre.
	AnyGenreLabel = "Any genre"
	// AnyDecadeLabel lists the albums of every decade.
	AnyDecadeLabel = "Any decade"
)

// AppearanceLabel returns the label an appearance choice shows for a ui.appearance value.
//
// Parameters:
//   - mode: the ui.appearance value, such as [theme.ModeDark].
//
// Returns:
//   - string: Auto, Dark or Light.
func AppearanceLabel(mode string) string {
	switch mode {
	case theme.ModeDark:
		return "Dark"
	case theme.ModeLight:
		return "Light"
	default:
		return "Auto"
	}
}

// Selected returns how a list's title counts the rows the user picked.
//
// Parameters:
//   - count: how many rows are picked.
//
// Returns:
//   - string: such as 4 selected, or "" while none is picked.
func Selected(count int) string {
	if count == 0 {
		return ""
	}

	return format.Thousands(count) + " selected"
}

// Decade names a decade by its first year, as the decade menu and the breadcrumb show it.
//
// Parameters:
//   - first: the decade's first year, such as 1990.
//
// Returns:
//   - string: such as 1990s.
func Decade(first int) string {
	return strconv.Itoa(first) + "s"
}
