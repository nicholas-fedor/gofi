// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// OpenArtistMsg asks the TUI to open an artist's albums on the artist's own source, as enter on
// an artist found by a search or kept as a favorite does. The view that sends the message keeps
// its state for the TUI to show again.
type OpenArtistMsg struct {
	// Artist is the artist, whose Source and Ref list their albums.
	Artist catalog.Artist
}

// OpenAlbumMsg asks the TUI to open an album's detail on the album's own source, which becomes the
// active one, as enter on a favorite album does. The Albums tab opens with every album of the
// source under the detail.
type OpenAlbumMsg struct {
	// Track is the Ref of the album's track the cursor goes to once the tracks load, or "" for
	// the first track.
	Track string
	// Album is the album, whose Source and Ref load its tracks.
	Album catalog.Album
}

// OpenTabMsg asks the TUI to open a tab's view, as its number key does.
type OpenTabMsg struct {
	// Tab is the tab.
	Tab TabNumber
}

// FocusSourceMsg asks the TUI to open the Sources view with a source's card in focus, which the
// Sources view takes too.
type FocusSourceMsg struct {
	// Key is the source's key. A key the Sources view does not hold leaves its focus where it is.
	Key string
}

// CloseArtistMsg asks the TUI to leave the artist whose albums the Albums view lists, as esc does
// there: the view lists every album again, or the search the artist was found by shows again.
type CloseArtistMsg struct{}

// ActivateSourceMsg asks the TUI to make another source the active one, which every tab that
// lists a source then lists, as a pick in a source menu or the source keys do.
type ActivateSourceMsg struct {
	// Key is the source to make active, or "" to step through the sources by Step.
	Key string
	// Step is how many places to step through the sources that list a catalog, such as 1 for
	// the next one or -1 for the one before, when Key is "".
	Step int
}

// OpenSettingsMsg asks the TUI to open the Settings view on a section, with the focus on its
// controls, as the local files' Edit button does for the Library section.
type OpenSettingsMsg struct {
	// Section is the section.
	Section SettingsSection
}

// OpenLogMsg asks the TUI to open the Settings view on its Log section, with the cursor on the
// newest entry of a failure, as a click on a failure's toast does.
type OpenLogMsg struct {
	// Failure is the failure's text, as the log has it, or "" for the newest entry.
	Failure string
}

// SettingsSection is a section of the Settings view that another part of the TUI opens it on.
type SettingsSection int

// RefreshMsg asks the TUI to refresh the active source and list it again, as ctrl+r does, such as
// after the source was signed in to again.
type RefreshMsg struct{}

// SourcesChangedMsg tells the TUI that the Sources view changed the source list: a source joined
// or left search, or was removed. From its next query, the search uses the new list.
type SourcesChangedMsg struct {
	// Switched reports whether the active source changed, because the removed source was
	// active. The caller then lists the new active source.
	Switched bool
}

// SourceSearchMsg delivers the outcome of putting a source in search or leaving it out. It comes
// from the Sources view's own change or from a change the caller made elsewhere, such as a gofi
// source command.
type SourceSearchMsg struct {
	// Err is the change's failure, or nil.
	Err error
	// Key is the key of the source.
	Key string
	// On reports whether the source was put in search.
	On bool
}

// The sections of the Settings view another part of the TUI opens it on.
const (
	// SettingsLibrary is the Library section, where the music folders are set.
	SettingsLibrary SettingsSection = iota + 1
	// SettingsScrobbling is the Scrobbling section, where the scrobbling services are linked.
	SettingsScrobbling
)
